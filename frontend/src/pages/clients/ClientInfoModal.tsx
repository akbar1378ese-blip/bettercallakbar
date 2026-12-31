import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Divider, Modal, Popover, Spin, Tag, Tooltip, message } from 'antd';
import { CopyOutlined, EyeOutlined, QrcodeOutlined, ReloadOutlined } from '@ant-design/icons';

import { ClipboardManager, HttpUtil, IntlUtil, SizeFormatter } from '@/utils';
import { formatInboundLabel } from '@/lib/inbounds/label';
import { normalizeClientIps, type ClientIpInfo } from '@/lib/clients/ip-log';
import { clientRemainingBytes } from '@/lib/clients/traffic-display';
import { useDatepicker } from '@/hooks/useDatepicker';
import type { ClientRecord, InboundOption } from '@/hooks/useClients';
import { isPostQuantumLink } from '@/lib/xray/inbound-link';
import { LinkTags, linkMetaText, parseLinkParts } from '@/lib/xray/link-label';
import { QrPanel } from '@/pages/inbounds/qr';
import ConfigBlock from '@/components/clients/ConfigBlock';
import ClientActivityControl from './ClientActivityControl';
import { buildWireguardClientConfig, findWireguardInbound, isWireguardClient } from './wireguardConfig';
import './ClientInfoModal.css';

const INBOUND_PROTOCOL_COLORS: Record<string, string> = {
  vless: 'blue',
  vmess: 'geekblue',
  trojan: 'volcano',
  shadowsocks: 'magenta',
  hysteria: 'cyan',
  hysteria2: 'green',
  wireguard: 'gold',
  http: 'purple',
  mixed: 'lime',
  tunnel: 'orange',
};

const INBOUND_CHIP_LIMIT = 1;

interface SubSettings {
  enable: boolean;
  subURI: string;
  subJsonURI: string;
  subJsonEnable: boolean;
  subClashURI: string;
  subClashEnable: boolean;
  publicHost?: string;
}

interface ClientInfoModalProps {
  open: boolean;
  client: ClientRecord | null;
  inboundsById: Record<number, InboundOption>;
  isOnline: boolean;
  subSettings?: SubSettings;
  onOpenChange: (open: boolean) => void;
}

interface ApiMsg<T = unknown> {
  success?: boolean;
  msg?: string;
  obj?: T;
}

const DEFAULT_SUB: SubSettings = {
  enable: false,
  subURI: '',
  subJsonURI: '',
  subJsonEnable: false,
  subClashURI: '',
  subClashEnable: false,
  publicHost: '',
};

export default function ClientInfoModal({
  open,
  client,
  inboundsById,
  isOnline,
  subSettings = DEFAULT_SUB,
  onOpenChange,
}: ClientInfoModalProps) {
  const { datepicker } = useDatepicker();
  const { t } = useTranslation();
  const expiryLabel = (ts?: number) => {
    if (!ts) return '∞';
    if (ts < 0) {
      const days = Math.round(ts / -86400000);
      return `${t('pages.clients.delayedStart')}: ${days}d`;
    }
    return IntlUtil.formatDate(ts, datepicker);
  };
  const dateLabel = (ts?: number) => (!ts || ts <= 0 ? '-' : IntlUtil.formatDate(ts, datepicker));
  const [messageApi, messageContextHolder] = message.useMessage();
  const [links, setLinks] = useState<string[]>([]);
  const [linksLoading, setLinksLoading] = useState(false);
  const [linksError, setLinksError] = useState('');
  const [clientIps, setClientIps] = useState<ClientIpInfo[]>([]);
  const [ipsLoading, setIpsLoading] = useState(false);
  const [ipsClearing, setIpsClearing] = useState(false);
  const [ipsModalOpen, setIpsModalOpen] = useState(false);
  type GeoInfo = { status?: string; message?: string; country?: string; regionName?: string; city?: string; isp?: string; org?: string };
  const [ipGeo, setIpGeo] = useState<Record<string, GeoInfo>>({});
  const [ipGeoLoading, setIpGeoLoading] = useState<Record<string, boolean>>({});
  const [geoData, setGeoData] = useState<Record<string, unknown>>({});
  const [geoLoading, setGeoLoading] = useState(false);
  type HwidInfo = { id: number; firstSeen: number; lastSeen: number; userAgent: string; deviceOs: string; osVersion: string; deviceModel: string; fingerprint: string };
  const [hwids, setHwids] = useState<HwidInfo[]>([]);
  const [hwidsLoading, setHwidsLoading] = useState(false);

  useEffect(() => {
    if (!open) {
      setLinks([]);
      setLinksLoading(false);
      setLinksError('');
      setClientIps([]);
      setIpsModalOpen(false);
      setGeoData({});
      return;
    }
    if (!client?.subId) {
      setLinks([]);
      setLinksLoading(false);
      setLinksError('');
      return;
    }

    let cancelled = false;
    setLinks([]);
    setLinksLoading(true);
    setLinksError('');

    (async () => {
      try {
        const msg = await HttpUtil.get(
          `/panel/api/clients/subLinks/${encodeURIComponent(client.subId!)}`,
          undefined,
          { silent: true },
        ) as ApiMsg<string[]>;
        if (cancelled) return;

        if (!msg?.success) {
          setLinksError(msg?.msg?.trim() || t('pages.clients.configLoadError', {
            defaultValue: 'Failed to load client configurations.',
          }));
          return;
        }
        if (!Array.isArray(msg.obj)) {
          setLinksError(t('pages.clients.configInvalidResponse', {
            defaultValue: 'The server returned an invalid configuration response.',
          }));
          return;
        }
        setLinks(msg.obj);
      } catch (error) {
        if (cancelled) return;
        setLinksError(error instanceof Error && error.message
          ? error.message
          : t('pages.clients.configLoadError', {
              defaultValue: 'Failed to load client configurations.',
            }));
      } finally {
        if (!cancelled) setLinksLoading(false);
      }
    })();

    return () => { cancelled = true; };
  }, [open, client?.subId, t]);

  useEffect(() => {
    if (!open || !client?.email) return;
    let cancelled = false;
    setHwidsLoading(true);
    (async () => {
      try {
        const msg = await HttpUtil.post(`/panel/api/clients/hwids/${encodeURIComponent(client.email)}`, undefined, { silent: true }) as ApiMsg<HwidInfo[]>;
        if (!cancelled) setHwids(Array.isArray(msg?.obj) ? msg.obj : []);
      } catch {
        if (!cancelled) setHwids([]);
      } finally {
        if (!cancelled) setHwidsLoading(false);
      }
    })();
    return () => { cancelled = true; };
  }, [open, client?.email]);

  const traffic = client?.traffic || null;
  const totalBytes = client?.totalGB || 0;
  const used = (traffic?.up || 0) + (traffic?.down || 0);
  const remaining = useMemo(
    () => clientRemainingBytes(totalBytes, traffic?.up || 0, traffic?.down || 0),
    [totalBytes, traffic?.up, traffic?.down],
  );

  const subLink = useMemo(() => {
    if (!client?.subId || !subSettings?.subURI) return '';
    return subSettings.subURI + client.subId;
  }, [client?.subId, subSettings?.subURI]);

  const subJsonLink = useMemo(() => {
    if (!client?.subId) return '';
    if (!subSettings?.subJsonEnable || !subSettings?.subJsonURI) return '';
    return subSettings.subJsonURI + client.subId;
  }, [client?.subId, subSettings?.subJsonEnable, subSettings?.subJsonURI]);

  const subClashLink = useMemo(() => {
    if (!client?.subId) return '';
    if (!subSettings?.subClashEnable || !subSettings?.subClashURI) return '';
    return subSettings.subClashURI + client.subId;
  }, [client?.subId, subSettings?.subClashEnable, subSettings?.subClashURI]);

  const showSubscription = !!(subSettings?.enable && client?.subId);
  const hasPostQuantumLinks = useMemo(() => links.some(isPostQuantumLink), [links]);
  const wgInbound = useMemo(() => findWireguardInbound(client, inboundsById), [client, inboundsById]);
  const wgConfigText = useMemo(() => {
    if (!client || !wgInbound || !isWireguardClient(client)) return '';
    return buildWireguardClientConfig(client, wgInbound, window.location.hostname, subSettings?.publicHost ?? '');
  }, [client, wgInbound, subSettings?.publicHost]);

  async function copyValue(text: string) {
    if (!text) return;
    const ok = await ClipboardManager.copyText(String(text));
    if (ok) messageApi.success(t('copied'));
  }

  useEffect(() => {
    if (!open || !client?.email) return;
    if (localStorage.getItem('autoGeoLookup') !== '1') return;
    void (async () => {
      setGeoLoading(true);
      try {
        const msg = await HttpUtil.post<ClientIpInfo[] | string>(`/panel/api/clients/ips/${encodeURIComponent(client.email)}`);
        const ips = msg?.success ? normalizeClientIps(msg.obj) : [];
        setClientIps(ips);
        if (ips.length === 0) { setGeoData({}); return; }
        const results: Record<string, unknown> = {};
        for (const ci of ips) {
          const ip = (ci.ip || '').trim();
          if (!ip) continue;
          try {
            const payload = await HttpUtil.get<Record<string, unknown>>(`/panel/api/server/geoip/${encodeURIComponent(ip)}`);
            const json = (payload?.obj ?? payload) as Record<string, unknown>;
            if (json?.status === 'success') {
              results[ip] = json;
            } else {
              results[ip] = { status: 'fail', message: json?.message || payload?.msg || 'GeoIP lookup failed' };
            }
          } catch (e) { results[ip] = { status: 'fail', message: String(e) }; }
        }
        setGeoData(results);
      } finally { setGeoLoading(false); }
    })();
  }, [open, client?.email]);

  async function loadIps() {
    if (!client?.email) return;
    setIpsLoading(true);
    try {
      const msg = await HttpUtil.post(`/panel/api/clients/ips/${encodeURIComponent(client.email)}`) as ApiMsg<unknown[]>;
      if (!msg?.success) { setClientIps([]); return; }
      setClientIps(normalizeClientIps(msg.obj));
    } finally {
      setIpsLoading(false);
    }
  }

  async function clearIps() {
    if (!client?.email) return;
    setIpsClearing(true);
    try {
      const msg = await HttpUtil.post(`/panel/api/clients/clearIps/${encodeURIComponent(client.email)}`) as ApiMsg;
      if (msg?.success) setClientIps([]);
    } finally {
      setIpsClearing(false);
    }
  }

  function openIpsModal() {
    setIpsModalOpen(true);
    if (clientIps.length === 0) void loadIps();
  }

  return (
    <>
      {messageContextHolder}
      <Modal
        className="client-info-modal"
        open={open}
        title={client ? `${t('pages.clients.clientInfo')} — ${client.email}` : t('pages.clients.clientInfo')}
        footer={null}
        width={640}
        onCancel={() => onOpenChange(false)}
      >
        {client && (
          <>
            <table className="info-table block">
              <tbody>
                <tr>
                  <td>{t('pages.clients.online')}</td>
                  <td>
                    {client.enable && isOnline
                      ? <Tag color="green">{t('pages.clients.online')}</Tag>
                      : <Tag>{t('pages.clients.offline')}</Tag>}
                    <span className="hint">{t('lastOnline')}: {dateLabel(traffic?.lastOnline)}</span>
                  </td>
                </tr>
                <tr>
                  <td>{t('status')}</td>
                  <td>
                    <Tag color={client.enable ? 'green' : 'default'}>
                      {client.enable ? t('enabled') : t('disabled')}
                    </Tag>
                  </td>
                </tr>
                <tr>
                  <td>
                    {t('pages.clients.activity.monitoring', {
                      defaultValue: 'Activity Monitoring',
                    })}
                  </td>
                  <td>
                    <ClientActivityControl
                      email={client.email}
                      active={open}
                    />
                  </td>
                </tr>
                <tr>
                  <td>{t('pages.clients.email')}</td>
                  <td>
                    {client.email
                      ? <Tag color="green">{client.email}</Tag>
                      : <Tag color="red">{t('none')}</Tag>}
                  </td>
                </tr>
                <tr>
                  <td>{t('pages.clients.subId')}</td>
                  <td>
                    <Tag className="info-large-tag">{client.subId || '-'}</Tag>
                    {client.subId && (
                      <Button size="small" type="text" icon={<CopyOutlined />} aria-label={t('copy')} onClick={() => copyValue(client.subId!)} />
                    )}
                  </td>
                </tr>
                {client.uuid && (
                  <tr>
                    <td>{t('pages.clients.uuid')}</td>
                    <td>
                      <Tag className="info-large-tag">{client.uuid}</Tag>
                      <Button size="small" type="text" icon={<CopyOutlined />} aria-label={t('copy')} onClick={() => copyValue(client.uuid!)} />
                    </td>
                  </tr>
                )}
                {client.password && (
                  <tr>
                    <td>{t('password')}</td>
                    <td>
                      <Tag className="info-large-tag">{client.password}</Tag>
                      <Button size="small" type="text" icon={<CopyOutlined />} aria-label={t('copy')} onClick={() => copyValue(client.password!)} />
                    </td>
                  </tr>
                )}
                {client.auth && (
                  <tr>
                    <td>{t('pages.clients.auth')}</td>
                    <td>
                      <Tag className="info-large-tag">{client.auth}</Tag>
                      <Button size="small" type="text" icon={<CopyOutlined />} aria-label={t('copy')} onClick={() => copyValue(client.auth!)} />
                    </td>
                  </tr>
                )}
                <tr>
                  <td>{t('pages.clients.flow')}</td>
                  <td>
                    {client.flow ? <Tag>{client.flow}</Tag> : <Tag color="orange">{t('none')}</Tag>}
                  </td>
                </tr>
                <tr>
                  <td>{t('pages.inbounds.traffic')}</td>
                  <td>
                    <Tag>
                      ↑ {SizeFormatter.sizeFormat(traffic?.up || 0)}
                      {' '}/ ↓ {SizeFormatter.sizeFormat(traffic?.down || 0)}
                    </Tag>
                    <span className="hint">
                      {SizeFormatter.sizeFormat(used)} / {totalBytes > 0 ? SizeFormatter.sizeFormat(totalBytes) : '∞'}
                    </span>
                  </td>
                </tr>
                <tr>
                  <td>{t('remained')}</td>
                  <td>
                    {remaining === null
                      ? <Tag color="purple">∞</Tag>
                      : <Tag color={remaining > 0 ? '' : 'red'}>{SizeFormatter.sizeFormat(remaining)}</Tag>}
                  </td>
                </tr>
                <tr>
                  <td>{t('pages.inbounds.expireDate')}</td>
                  <td>
                    {!client.expiryTime
                      ? <Tag color="purple">∞</Tag>
                      : <Tag color={client.expiryTime < 0 ? 'blue' : undefined}>{expiryLabel(client.expiryTime)}</Tag>}
                    {(client.expiryTime ?? 0) > 0 && (
                      <span className="hint">{IntlUtil.formatRelativeTime(client.expiryTime)}</span>
                    )}
                  </td>
                </tr>
                <tr>
                  <td>{t('pages.clients.ipLimit')}</td>
                  <td>{!client.limitIp ? <Tag>∞</Tag> : <Tag>{client.limitIp}</Tag>}</td>
                </tr>
                <tr>
                  <td>{t('pages.inbounds.IPLimitlog')}</td>
                  <td>
                    <Button size="small" icon={<EyeOutlined />} aria-label={t('pages.clients.ipLog')} loading={ipsLoading} onClick={openIpsModal}>
                      {clientIps.length > 0 ? clientIps.length : ''}
                    </Button>
                  </td>
                </tr>
                <tr>
                  <td>{t('pages.clients.devices', { defaultValue: 'Devices / Apps' })}</td>
                  <td>
                    {hwidsLoading ? <Spin size="small" /> : hwids.length === 0 ? <span className="hint">-</span> : (
                      <div style={{ fontSize: 12, lineHeight: 1.8 }}>
                        {hwids.map((h) => {
                          const name = [h.deviceModel, h.deviceOs, h.osVersion].filter(Boolean).join(' / ');
                          const seen = h.lastSeen ? new Date(h.lastSeen).toLocaleString() : '';
                          const first = h.firstSeen ? new Date(h.firstSeen).toLocaleString() : '';
                          return (
                            <div key={String(h.id || h.fingerprint)} style={{ padding: '4px 0', borderBottom: '1px solid rgba(128,128,128,0.15)' }}>
                              <div><b>{name || h.fingerprint || 'Unknown device'}</b></div>
                              {h.userAgent ? <div className="hint">UA: {h.userAgent}</div> : null}
                              <div className="hint">ID: {h.fingerprint}{first ? ` | first: ${first}` : ''}{seen ? ` | last: ${seen}` : ''}</div>
                            </div>
                          );
                        })}
                      </div>
                    )}
                    <div style={{ marginTop: 6, color: '#888', fontSize: 11 }}>
                      {t('pages.clients.devicesHint', { defaultValue: 'Shows client/app metadata reported by subscription headers (HWID/OS/model) when available.' })}
                    </div>
                  </td>
                </tr>
                <tr>
                  <td>User Region (approx)</td>
                  <td>
                    <Button size="small" loading={geoLoading} onClick={async () => {
                      if (!client?.email) return;
                      setGeoLoading(true);
                      try {
                        let ips = clientIps;
                        if (ips.length === 0) {
                          const msg = await HttpUtil.post<ClientIpInfo[] | string>(`/panel/api/clients/ips/${encodeURIComponent(client.email)}`);
                          ips = msg?.success ? normalizeClientIps(msg.obj) : [];
                          setClientIps(ips);
                        }
                        if (ips.length === 0) {
                          messageApi.info('No IPs found for this client yet.');
                          setGeoData({});
                          return;
                        }
                        const results: Record<string, unknown> = {};
                        for (const ci of ips) {
                          const ip = (ci.ip || '').trim();
                          if (!ip) continue;
                          try {
                            const payload = await HttpUtil.get<Record<string, unknown>>(`/panel/api/server/geoip/${encodeURIComponent(ip)}`);
                            const json = (payload?.obj ?? payload) as Record<string, unknown>;
                            if (json?.status === 'success') {
                              results[ip] = json;
                            } else {
                              results[ip] = { status: 'fail', message: json?.message || payload?.msg || 'GeoIP lookup failed' };
                            }
                          } catch (e) {
                            results[ip] = { status: 'fail', message: String(e) };
                          }
                        }
                        setGeoData(results);
                      } finally {
                        setGeoLoading(false);
                      }
                    }}>Lookup IPs</Button>
                    {Object.keys(geoData).length > 0 && (
                      <div style={{ marginTop: 8, fontSize: 12, lineHeight: 1.8 }}>
                        {Object.entries(geoData).map(([ip, data]) => {
                          const d = data as { status?: string; city?: string; regionName?: string; country?: string; lat?: number; lon?: number; message?: string; isp?: string; org?: string; as?: string; timezone?: string; zip?: string };
                          if (d.status !== 'success') {
                            return <div key={ip}><b>{ip}</b>: {d.message || 'lookup failed'}</div>;
                          }
                          const place = [d.city, d.regionName, d.country].filter(Boolean).join(', ');
                          const coords = (typeof d.lat === 'number' && typeof d.lon === 'number') ? `${d.lat}, ${d.lon}` : '';
                          return (
                            <div key={ip} style={{ padding: '6px 0', borderBottom: '1px solid rgba(128,128,128,0.2)' }}>
                              <div><b>{ip}</b>{place ? ` — ${place}` : ''}</div>
                              {coords && <div>Coords (approx): {coords}</div>}
                              {d.timezone && <div>Timezone: {d.timezone}</div>}
                              {d.isp && <div>ISP: {d.isp}</div>}
                              {d.org && <div>Org: {d.org}</div>}
                              {d.as && <div>AS: {d.as}</div>}
                            </div>
                          );
                        })}
                      </div>
                    )}
                    <div style={{ marginTop: 6, color: '#888', fontSize: 11 }}>Approximate IP-based location only. GPS/phone model are not available from server.</div>
                  </td>
                </tr>
                <tr>
                  <td>{t('pages.inbounds.createdAt')}</td>
                  <td><Tag>{dateLabel(client.createdAt)}</Tag></td>
                </tr>
                <tr>
                  <td>{t('pages.inbounds.updatedAt')}</td>
                  <td><Tag>{dateLabel(client.updatedAt)}</Tag></td>
                </tr>
                {client.group && (
                  <tr>
                    <td>{t('pages.clients.group')}</td>
                    <td><Tag color="geekblue">{client.group}</Tag></td>
                  </tr>
                )}
                {client.comment && (
                  <tr>
                    <td>{t('pages.clients.comment')}</td>
                    <td><Tag className="info-large-tag">{client.comment}</Tag></td>
                  </tr>
                )}
                <tr>
                  <td>{t('pages.clients.attachedInbounds')}</td>
                  <td>
                    {(() => {
                      const ids = client.inboundIds || [];
                      if (ids.length === 0) return <span className="hint">—</span>;
                      const visible = ids.slice(0, INBOUND_CHIP_LIMIT);
                      const overflow = ids.slice(INBOUND_CHIP_LIMIT);
                      const inboundChip = (id: number) => {
                        const ib = inboundsById[id];
                        const proto = (ib?.protocol || '').toLowerCase();
                        const color = INBOUND_PROTOCOL_COLORS[proto] ?? 'default';
                        const label = formatInboundLabel(ib?.tag, ib?.remark);
                        return (
                          <Tooltip key={id} title={label}>
                            <Tag color={color}>{label}</Tag>
                          </Tooltip>
                        );
                      };
                      return (
                        <div className="chips">
                          {visible.map((id) => inboundChip(id))}
                          {overflow.length > 0 && (
                            <Popover
                              trigger="click"
                              placement="bottomRight"
                              content={
                                <div className="chips chips-stack">
                                  {overflow.map((id) => inboundChip(id))}
                                </div>
                              }
                            >
                              <Tag color="default" className="chip-more">
                                +{overflow.length} {t('more') !== 'more' ? t('more') : 'more'}
                              </Tag>
                            </Popover>
                          )}
                        </div>
                      );
                    })()}
                  </td>
                </tr>
              </tbody>
            </table>

            {showSubscription && subLink && (
              <>
                <Divider>{t('subscription.title')}</Divider>
                <div className="link-row">
                  <Tag color="green" className="link-row-tag">SUB</Tag>
                  <a
                    href={subLink}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="link-row-title link-row-title-anchor"
                    title={subLink}
                  >
                    {subLink}
                  </a>
                  <div className="link-row-actions">
                    <Tooltip title={t('copy')}>
                      <Button size="small" icon={<CopyOutlined />} aria-label={t('copy')} onClick={() => copyValue(subLink)} />
                    </Tooltip>
                    <Popover
                      trigger="click"
                      placement="left"
                      destroyOnHidden
                      content={<QrPanel value={subLink} remark={`${client.email} — ${t('subscription.title')}`} size={220} />}
                    >
                      <Tooltip title={t('pages.clients.qrCode')}>
                        <Button size="small" icon={<QrcodeOutlined />} aria-label={t('pages.clients.qrCode')} />
                      </Tooltip>
                    </Popover>
                  </div>
                </div>
                {subJsonLink && (
                  <div className="link-row">
                    <Tag color="purple" className="link-row-tag">JSON</Tag>
                    <a
                      href={subJsonLink}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="link-row-title link-row-title-anchor"
                      title={subJsonLink}
                    >
                      {subJsonLink}
                    </a>
                    <div className="link-row-actions">
                      <Tooltip title={t('copy')}>
                        <Button size="small" icon={<CopyOutlined />} aria-label={t('copy')} onClick={() => copyValue(subJsonLink)} />
                      </Tooltip>
                      <Popover
                        trigger="click"
                        placement="left"
                        destroyOnHidden
                        content={<QrPanel value={subJsonLink} remark={`${client.email} — JSON`} size={220} />}
                      >
                        <Tooltip title={t('pages.clients.qrCode')}>
                          <Button size="small" icon={<QrcodeOutlined />} aria-label={t('pages.clients.qrCode')} />
                        </Tooltip>
                      </Popover>
                    </div>
                  </div>
                )}
                {subClashLink && (
                  <div className="link-row">
                    <Tooltip title="Clash / Mihomo">
                      <Tag color="gold" className="link-row-tag">CLASH</Tag>
                    </Tooltip>
                    <a
                      href={subClashLink}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="link-row-title link-row-title-anchor"
                      title={subClashLink}
                    >
                      {subClashLink}
                    </a>
                    <div className="link-row-actions">
                      <Tooltip title={t('copy')}>
                        <Button size="small" icon={<CopyOutlined />} aria-label={t('copy')} onClick={() => copyValue(subClashLink)} />
                      </Tooltip>
                      <Popover
                        trigger="click"
                        placement="left"
                        destroyOnHidden
                        content={<QrPanel value={subClashLink} remark={`${client.email} — Clash / Mihomo`} size={220} />}
                      >
                        <Tooltip title={t('pages.clients.qrCode')}>
                          <Button size="small" icon={<QrcodeOutlined />} aria-label={t('pages.clients.qrCode')} />
                        </Tooltip>
                      </Popover>
                    </div>
                  </div>
                )}
              </>
            )}

            {client.subId && (
              <>
                <Divider>{t('pages.inbounds.copyLink')}</Divider>
                <Spin spinning={linksLoading}>
                  {linksError && (
                    <Alert
                      type="error"
                      showIcon
                      title={t('pages.clients.configLoadErrorTitle', {
                        defaultValue: 'Configuration loading failed',
                      })}
                      description={linksError}
                      className="client-config-alert"
                    />
                  )}
                  {!linksLoading && !linksError && links.length === 0 && (
                    <Alert
                      type="info"
                      showIcon
                      title={t('pages.clients.noGeneratedConfigs', {
                        defaultValue: 'No client configurations were generated.',
                      })}
                      description={t('pages.clients.noGeneratedConfigsHint', {
                        defaultValue: 'Check that the client is attached to at least one enabled and supported inbound.',
                      })}
                      className="client-config-alert"
                    />
                  )}
                  {hasPostQuantumLinks && (
                    <Alert
                      type="info"
                      showIcon
                      title={t('pages.clients.postQuantumQrUnavailable', {
                        defaultValue: 'Direct QR is unavailable for post-quantum configs',
                      })}
                      description={showSubscription && subLink
                        ? t('pages.clients.postQuantumQrUseSubscription', {
                            defaultValue: 'These configs contain a large post-quantum parameter. Copy the config directly, or scan the subscription QR above.',
                          })
                        : t('pages.clients.postQuantumQrCopy', {
                            defaultValue: 'These configs contain a large post-quantum parameter. Copy the config directly instead.',
                          })}
                      className="client-config-alert"
                    />
                  )}
                  {links.map((link, idx) => {
                    const parts = parseLinkParts(link);
                    const fallback = `${t('pages.clients.link')} ${idx + 1}`;
                    const rowTitle = (parts && linkMetaText(parts)) || fallback;
                    const qrRemark = parts?.remark || rowTitle;
                    const canQr = !isPostQuantumLink(link);
                    return (
                      <div key={idx} className="link-row">
                        {parts
                          ? <LinkTags parts={parts} />
                          : <Tag className="link-row-tag">LINK</Tag>}
                        <span className="link-row-title" title={link}>{rowTitle}</span>
                        <div className="link-row-actions">
                          <Tooltip title={t('copy')}>
                            <Button
                              size="small"
                              type={canQr ? 'default' : 'primary'}
                              icon={<CopyOutlined />}
                              aria-label={t('copy')}
                              onClick={() => copyValue(link)}
                            >
                              {!canQr && t('pages.clients.copyConfig', { defaultValue: 'Copy config' })}
                            </Button>
                          </Tooltip>
                          {canQr ? (
                            <Popover
                              trigger="click"
                              placement="left"
                              destroyOnHidden
                              content={<QrPanel value={link} remark={qrRemark} size={220} />}
                            >
                              <Tooltip title={t('pages.clients.qrCode')}>
                                <Button size="small" icon={<QrcodeOutlined />} aria-label={t('pages.clients.qrCode')} />
                              </Tooltip>
                            </Popover>
                          ) : (
                            <Tooltip title={t('pages.clients.postQuantumQrUnavailable', {
                              defaultValue: 'Direct QR is unavailable for post-quantum configs',
                            })}>
                              <span>
                                <Button
                                  size="small"
                                  disabled
                                  icon={<QrcodeOutlined />}
                                  aria-label={t('pages.clients.postQuantumQrUnavailable', {
                                    defaultValue: 'Direct QR is unavailable for post-quantum configs',
                                  })}
                                />
                              </span>
                            </Tooltip>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </Spin>
              </>
            )}

            {wgConfigText && client && (
              <>
                <Divider>{t('pages.clients.wireguardConfig')}</Divider>
                <ConfigBlock
                  label={t('pages.clients.config')}
                  text={wgConfigText}
                  fileName={`${client.email}.conf`}
                  qrRemark={client.email || 'peer'}
                />
              </>
            )}
          </>
        )}
      </Modal>

      <Modal
        open={ipsModalOpen}
        title={`${t('pages.inbounds.IPLimitlog')}${client?.email ? ` — ${client.email}` : ''}`}
        width={620}
        onCancel={() => setIpsModalOpen(false)}
        footer={[
          <Button key="refresh" icon={<ReloadOutlined />} loading={ipsLoading} onClick={loadIps}>
            {t('refresh')}
          </Button>,
          <Button key="clear" danger loading={ipsClearing} disabled={clientIps.length === 0} onClick={clearIps}>
            {t('pages.clients.clearAll')}
          </Button>,
          <Button key="close" type="primary" onClick={() => setIpsModalOpen(false)}>
            {t('close')}
          </Button>,
        ]}
      >
        <div style={{ marginBottom: 10, fontSize: 12, lineHeight: 1.8 }}>
          <div><b>{t('pages.clients.connectedIps', { defaultValue: 'Connected IPs' })}:</b> {clientIps.length}</div>
          {clientIps[0]?.time ? <div className="hint">{t('lastOnline', { defaultValue: 'Last online' })}: {clientIps[0].time}</div> : null}
          {hwids.length > 0 ? (
            <div className="hint">{t('pages.clients.devices', { defaultValue: 'Devices / Apps' })}: {hwids.map((h) => [h.deviceModel, h.deviceOs, h.osVersion].filter(Boolean).join(' ') || h.fingerprint).filter(Boolean).join(' | ')}</div>
          ) : null}
        </div>
        {clientIps.length > 0 ? (
          <div style={{ maxHeight: 420, overflowY: 'auto' }}>
            {clientIps.map((entry, idx) => {
              const g = ipGeo[entry.ip];
              const gLoading = !!ipGeoLoading[entry.ip];
              const gText = g?.status === 'success' ? [g.city, g.regionName, g.country].filter(Boolean).join(', ') : (g?.message || '');
              return (
                <div key={idx} style={{ marginBottom: 8, padding: '8px 10px', border: '1px solid rgba(128,128,128,0.2)', borderRadius: 8 }}>
                  <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
                    <Tag color="blue" style={{ marginInlineEnd: 0, fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace' }}>{entry.ip}</Tag>
                    {entry.time ? <span className="hint">{entry.time}</span> : null}
                    {entry.node ? <Tag color="geekblue">@ {entry.node}</Tag> : <Tag>{t('pages.inbounds.local', { defaultValue: 'Local' })}</Tag>}
                    <Button size="small" loading={gLoading} onClick={async () => {
                      setIpGeoLoading((p) => ({ ...p, [entry.ip]: true }));
                      try {
                        const payload = await HttpUtil.get<Record<string, unknown>>(`/panel/api/server/geoip/${encodeURIComponent(entry.ip)}`);
                        const json = (payload?.obj ?? payload) as Record<string, unknown>;
                        setIpGeo((p) => ({ ...p, [entry.ip]: json?.status === 'success' ? json : { status: 'fail', message: (json?.message as string) || payload?.msg || 'lookup failed' } }));
                      } catch (e) {
                        setIpGeo((p) => ({ ...p, [entry.ip]: { status: 'fail', message: String(e) } }));
                      } finally {
                        setIpGeoLoading((p) => ({ ...p, [entry.ip]: false }));
                      }
                    }}>{t('pages.clients.geoLookup', { defaultValue: 'GeoIP' })}</Button>
                  </div>
                  {gText ? <div className="hint" style={{ marginTop: 4 }}>{gText}{g?.isp ? ` | ISP: ${g.isp}` : ''}{g?.org ? ` | Org: ${g.org}` : ''}</div> : null}
                </div>
              );
            })}
          </div>
        ) : (
          <Tag>{t('tgbot.noIpRecord')}</Tag>
        )}
      </Modal>
    </>
  );
}


