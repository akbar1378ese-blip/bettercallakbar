import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Card,
  Col,
  Divider,
  InputNumber,
  message,
  Modal,
  Popconfirm,
  Row,
  Space,
  Statistic,
  Switch,
  Table,
  Tag,
  Tooltip,
} from 'antd';
import type { TableColumnsType } from 'antd';
import {
  ReloadOutlined,
  SafetyOutlined,
  StopOutlined,
  ThunderboltOutlined,
  WarningOutlined,
} from '@ant-design/icons';

import { HttpUtil } from '@/utils';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import './SecurityModal.css';

export interface SecurityFlaggedIP {
  ip: string;
  reason: string;
  requestCount: number;
  connectionCount: number;
  synRecvCount: number;
  rejectedCount: number;
  firstSeen: number;
  lastSeen: number;
  active: boolean;
  blocked: boolean;
}

export interface SecurityBlockedIP {
  ip: string;
  reason: string;
  blockedAt: number;
  auto: boolean;
  backend: string;
}

export interface SecuritySnapshot {
  supported: boolean;
  privileged: boolean;
  firewallBackend: string;
  enabled: boolean;
  autoBlock: boolean;
  panelRequestThreshold: number;
  connectionThreshold: number;
  synRecvThreshold: number;
  requestWindowSeconds: number;
  totalConnections: number;
  sampledAt: number;
  flagged: SecurityFlaggedIP[];
  blocked: SecurityBlockedIP[];
}

interface SecurityModalProps {
  open: boolean;
  onClose: () => void;
  onChanged?: () => void;
}

const POLL_INTERVAL = 5000;

function formatTimestamp(seconds: number): string {
  if (!seconds) return '-';
  return new Date(seconds * 1000).toLocaleString();
}

export default function SecurityModal({ open, onClose, onChanged }: SecurityModalProps) {
  const { t } = useTranslation();
  const { isMobile } = useMediaQuery();
  const [messageApi, messageContextHolder] = message.useMessage();
  const [snapshot, setSnapshot] = useState<SecuritySnapshot | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [busyIp, setBusyIp] = useState('');
  const [dirty, setDirty] = useState(false);
  const dirtyRef = useRef(false);
  const [autoBlock, setAutoBlock] = useState(false);
  const [enabled, setEnabled] = useState(true);
  const [requestThreshold, setRequestThreshold] = useState(240);
  const [connectionThreshold, setConnectionThreshold] = useState(120);
  const [synThreshold, setSynThreshold] = useState(60);

  const markDirty = useCallback(() => {
    dirtyRef.current = true;
    setDirty(true);
  }, []);

  const applyConfig = useCallback((value: SecuritySnapshot) => {
    if (dirtyRef.current) return;
    setEnabled(value.enabled);
    setAutoBlock(value.autoBlock);
    setRequestThreshold(value.panelRequestThreshold);
    setConnectionThreshold(value.connectionThreshold);
    setSynThreshold(value.synRecvThreshold);
  }, []);

  const refresh = useCallback(async (silent: boolean) => {
    if (!silent) setLoading(true);
    try {
      const msg = await HttpUtil.get<SecuritySnapshot>(
        '/panel/api/server/securityStatus',
        undefined,
        { silent: true },
      );
      if (msg?.success && msg.obj) {
        setSnapshot(msg.obj);
        applyConfig(msg.obj);
      }
    } finally {
      if (!silent) setLoading(false);
    }
  }, [applyConfig]);

  useEffect(() => {
    if (!open) return;
    dirtyRef.current = false;
    setDirty(false);
    void refresh(false);
    const timer = window.setInterval(() => {
      void refresh(true);
    }, POLL_INTERVAL);
    return () => window.clearInterval(timer);
  }, [open, refresh]);

  const handleBlock = useCallback(async (ip: string) => {
    setBusyIp(ip);
    try {
      const msg = await HttpUtil.post(
        '/panel/api/server/securityBlockIP',
        { ip },
        { silentSuccess: true },
      );
      if (msg?.success) {
        messageApi.success(t('pages.index.securityBlockedOk'));
        await refresh(true);
        onChanged?.();
      }
    } finally {
      setBusyIp('');
    }
  }, [messageApi, onChanged, refresh, t]);

  const handleUnblock = useCallback(async (ip: string) => {
    setBusyIp(ip);
    try {
      const msg = await HttpUtil.post(
        '/panel/api/server/securityUnblockIP',
        { ip },
        { silentSuccess: true },
      );
      if (msg?.success) {
        messageApi.success(t('pages.index.securityUnblockedOk'));
        await refresh(true);
        onChanged?.();
      }
    } finally {
      setBusyIp('');
    }
  }, [messageApi, onChanged, refresh, t]);

  const handleSave = useCallback(async () => {
    setSaving(true);
    try {
      const msg = await HttpUtil.post(
        '/panel/api/server/securityConfig',
        {
          enabled,
          autoBlock,
          panelRequestThreshold: requestThreshold,
          connectionThreshold,
          synRecvThreshold: synThreshold,
        },
        { silentSuccess: true, headers: { 'Content-Type': 'application/json' } },
      );
      if (msg?.success) {
        dirtyRef.current = false;
        setDirty(false);
        messageApi.success(t('pages.index.securitySaved'));
        await refresh(true);
        onChanged?.();
      }
    } finally {
      setSaving(false);
    }
  }, [autoBlock, connectionThreshold, enabled, messageApi, onChanged, refresh, requestThreshold, synThreshold, t]);

  const reasonLabel = useCallback((reason: string) => {
    if (reason === 'panel_request_flood') return t('pages.index.securityReasonPanel');
    if (reason === 'syn_flood') return t('pages.index.securityReasonSyn');
    if (reason === 'connection_flood') return t('pages.index.securityReasonConnection');
    return reason || '-';
  }, [t]);

  const reasonColor = useCallback((reason: string) => {
    if (reason === 'syn_flood') return 'red';
    if (reason === 'connection_flood') return 'orange';
    if (reason === 'panel_request_flood') return 'gold';
    return 'default';
  }, []);

  const flaggedColumns: TableColumnsType<SecurityFlaggedIP> = [
    {
      title: t('pages.index.securityIp'),
      dataIndex: 'ip',
      key: 'ip',
      render: (value: string) => <code>{value}</code>,
    },
    {
      title: t('pages.index.securityReason'),
      dataIndex: 'reason',
      key: 'reason',
      render: (value: string, row) => (
        <Space size={4}>
          <Tag color={reasonColor(value)}>{reasonLabel(value)}</Tag>
          {row.active ? <Tag color="red">{t('pages.index.securityActive')}</Tag> : <Tag>{t('pages.index.securityInactive')}</Tag>}
        </Space>
      ),
    },
    {
      title: t('pages.index.securityRequests'),
      dataIndex: 'requestCount',
      key: 'requestCount',
      render: (value: number) => (value > 0 ? value.toLocaleString() : '-'),
    },
    {
      title: t('pages.index.securityConnections'),
      dataIndex: 'connectionCount',
      key: 'connectionCount',
      render: (value: number) => (value > 0 ? value.toLocaleString() : '-'),
    },
    {
      title: t('pages.index.securityHalfOpen'),
      dataIndex: 'synRecvCount',
      key: 'synRecvCount',
      render: (value: number) => (value > 0 ? value.toLocaleString() : '-'),
    },
    {
      title: t('pages.index.securityLastSeen'),
      dataIndex: 'lastSeen',
      key: 'lastSeen',
      render: (value: number) => formatTimestamp(value),
    },
    {
      title: '',
      key: 'actions',
      render: (_, row) => (
        <Popconfirm
          title={t('pages.index.securityConfirmBlock', { ip: row.ip })}
          onConfirm={() => handleBlock(row.ip)}
          okText={t('pages.index.securityBlock')}
          cancelText={t('cancel')}
        >
          <Button danger size="small" icon={<StopOutlined />} loading={busyIp === row.ip}>
            {t('pages.index.securityBlock')}
          </Button>
        </Popconfirm>
      ),
    },
  ];

  const blockedColumns: TableColumnsType<SecurityBlockedIP> = [
    {
      title: t('pages.index.securityIp'),
      dataIndex: 'ip',
      key: 'ip',
      render: (value: string) => <code>{value}</code>,
    },
    {
      title: t('pages.index.securityReason'),
      dataIndex: 'reason',
      key: 'reason',
      render: (value: string) => <Tag color={reasonColor(value)}>{reasonLabel(value)}</Tag>,
    },
    {
      title: t('pages.index.securityFirewall'),
      dataIndex: 'backend',
      key: 'backend',
      render: (value: string) => value || '-',
    },
    {
      title: t('pages.index.securityBlockedAt'),
      dataIndex: 'blockedAt',
      key: 'blockedAt',
      render: (value: number) => formatTimestamp(value),
    },
    {
      title: '',
      key: 'actions',
      render: (_, row) => (
        <Popconfirm
          title={t('pages.index.securityConfirmUnblock', { ip: row.ip })}
          onConfirm={() => handleUnblock(row.ip)}
          okText={t('pages.index.securityUnblock')}
          cancelText={t('cancel')}
        >
          <Button size="small" loading={busyIp === row.ip}>
            {t('pages.index.securityUnblock')}
          </Button>
        </Popconfirm>
      ),
    },
  ];

  const firewallLabel = snapshot
    ? snapshot.firewallBackend === 'none'
      ? t('pages.index.securityNoFirewall')
      : snapshot.firewallBackend
    : '-';

  return (
    <Modal
      open={open}
      onCancel={onClose}
      footer={null}
      width={isMobile ? '100%' : 900}
      style={isMobile ? { top: 12, maxWidth: 'calc(100vw - 12px)' } : { top: 30 }}
      title={(
        <Space>
          <SafetyOutlined />
          <span>{t('pages.index.securityTitle')}</span>
        </Space>
      )}
    >
      {messageContextHolder}
      <div className="security-modal">
        <div className="security-toolbar">
          <span className="security-hint">{t('pages.index.securityHint')}</span>
          <Button icon={<ReloadOutlined />} loading={loading} onClick={() => refresh(false)}>
            {!isMobile && t('pages.index.securityRefresh')}
          </Button>
        </div>

        {snapshot && !snapshot.supported && (
          <Alert type="warning" showIcon message={t('pages.index.securityUnsupported')} />
        )}
        {snapshot && snapshot.supported && !snapshot.privileged && (
          <Alert type="info" showIcon message={t('pages.index.securityNotPrivileged')} />
        )}

        <Row gutter={[12, 12]} className="security-stats">
          <Col xs={8}>
            <Statistic
              title={t('pages.index.securityFlagged')}
              value={snapshot?.flagged.length ?? 0}
              prefix={<WarningOutlined />}
              valueStyle={snapshot && snapshot.flagged.length > 0 ? { color: 'var(--ant-color-warning)' } : undefined}
            />
          </Col>
          <Col xs={8}>
            <Statistic
              title={t('pages.index.securityBlocked')}
              value={snapshot?.blocked.length ?? 0}
              prefix={<StopOutlined />}
            />
          </Col>
          <Col xs={8}>
            <Statistic
              title={t('pages.index.securityTotalConnections')}
              value={snapshot?.totalConnections ?? 0}
              prefix={<ThunderboltOutlined />}
            />
          </Col>
        </Row>

        <Card size="small" className="security-config">
          <div className="security-config-head">
            <Space wrap size={16}>
              <Tooltip title={t('pages.index.securityEnabledHint')}>
                <Space>
                  <Switch
                    checked={enabled}
                    onChange={(value) => {
                      setEnabled(value);
                      markDirty();
                    }}
                    disabled={!snapshot?.supported}
                  />
                  <span>{t('pages.index.securityEnabled')}</span>
                </Space>
              </Tooltip>
              <Space>
                <Switch
                  checked={autoBlock}
                  onChange={(value) => {
                    setAutoBlock(value);
                    markDirty();
                  }}
                  disabled={!snapshot?.supported || !enabled}
                />
                <span>{t('pages.index.securityAutoBlock')}</span>
              </Space>
            </Space>
            <Tooltip title={t('pages.index.securityAutoBlockHint')}>
              <span className="security-firewall">
                {t('pages.index.securityFirewall')}: <Tag>{firewallLabel}</Tag>
              </span>
            </Tooltip>
          </div>
          <Row gutter={[12, 12]}>
            <Col xs={24} sm={8}>
              <div className="security-field-label">
                {t('pages.index.securityRequestThreshold', { seconds: snapshot?.requestWindowSeconds ?? 10 })}
              </div>
              <InputNumber
                min={10}
                max={100000}
                value={requestThreshold}
                onChange={(value) => {
                  setRequestThreshold(Number(value) || 240);
                  markDirty();
                }}
                style={{ width: '100%' }}
                disabled={!snapshot?.supported}
              />
            </Col>
            <Col xs={24} sm={8}>
              <div className="security-field-label">{t('pages.index.securityConnectionThreshold')}</div>
              <InputNumber
                min={5}
                max={100000}
                value={connectionThreshold}
                onChange={(value) => {
                  setConnectionThreshold(Number(value) || 120);
                  markDirty();
                }}
                style={{ width: '100%' }}
                disabled={!snapshot?.supported}
              />
            </Col>
            <Col xs={24} sm={8}>
              <div className="security-field-label">{t('pages.index.securitySynThreshold')}</div>
              <InputNumber
                min={5}
                max={100000}
                value={synThreshold}
                onChange={(value) => {
                  setSynThreshold(Number(value) || 60);
                  markDirty();
                }}
                style={{ width: '100%' }}
                disabled={!snapshot?.supported}
              />
            </Col>
          </Row>
          <div className="security-save">
            <Button
              type="primary"
              onClick={handleSave}
              loading={saving}
              disabled={!dirty || !snapshot?.supported}
            >
              {t('pages.index.securitySave')}
            </Button>
          </div>
        </Card>

        <Divider orientation="horizontal" titlePlacement="start" plain>
          {t('pages.index.securityFlagged')}
        </Divider>
        <Table<SecurityFlaggedIP>
          size="small"
          rowKey="ip"
          pagination={false}
          scroll={{ x: 720 }}
          dataSource={snapshot?.flagged ?? []}
          columns={flaggedColumns}
          locale={{ emptyText: t('pages.index.securityNoFlagged') }}
        />

        <Divider orientation="horizontal" titlePlacement="start" plain>
          {t('pages.index.securityBlocked')}
        </Divider>
        <Table<SecurityBlockedIP>
          size="small"
          rowKey="ip"
          pagination={false}
          scroll={{ x: 620 }}
          dataSource={snapshot?.blocked ?? []}
          columns={blockedColumns}
          locale={{ emptyText: t('pages.index.securityNoBlocked') }}
        />
      </div>
    </Modal>
  );
}
