import { lazy, useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button,
  Card,
  Col,
  ConfigProvider,
  Layout,
  message,
  Modal,
  Result,
  Row,
  Space,
  Spin,
  Statistic,
  Switch,
  Tag,
  Tooltip,
} from 'antd';
import {
  BarsOutlined,
  ControlOutlined,
  CloudServerOutlined,
  CloudDownloadOutlined,
  CloudUploadOutlined,
  ArrowUpOutlined,
  ArrowDownOutlined,
  GlobalOutlined,
  SwapOutlined,
  EyeOutlined,
  EyeInvisibleOutlined,
  ThunderboltOutlined,
  DesktopOutlined,
  DatabaseOutlined,
  ForkOutlined,
  CopyOutlined,
  TelegramFilled,
  SafetyOutlined,
  StopOutlined,
  WarningOutlined,
} from '@ant-design/icons';

import { HttpUtil, PromiseUtil, SizeFormatter, TimeFormatter, ClipboardManager, FileManager } from '@/utils';
import { formatPanelVersion } from '@/lib/panel-version';
import { activateOnKey } from '@/utils/a11y';
import { useTheme } from '@/hooks/useTheme';
import { useStatusQuery } from '@/api/queries/useStatusQuery';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { LazyMount } from '@/components/utility';
import ActionProgressModal from '@/components/feedback/ActionProgressModal';
import type { ActionProgressPhase } from '@/components/feedback/ActionProgressModal';
import { setMessageInstance } from '@/utils/messageBus';
import StatusCard from './StatusCard';
import XrayStatusCard from './XrayStatusCard';
import type { PanelUpdateInfo } from './PanelUpdateModal';
const JsonEditor = lazy(() => import('@/components/form/JsonEditor'));
const PanelUpdateModal = lazy(() => import('./PanelUpdateModal'));
const LogModal = lazy(() => import('./LogModal'));
const BackupModal = lazy(() => import('./BackupModal'));

const XrayLogModal = lazy(() => import('./XrayLogModal'));
const VersionModal = lazy(() => import('./VersionModal'));
const SecurityModal = lazy(() => import('./SecurityModal'));
import SwapModal from './SwapModal';
import type { SecuritySnapshot } from './SecurityModal';
import './IndexPage.css';

type CoreActionId = 'stopXray' | 'restartXray' | 'startAllCores' | 'restartAllCores';

interface CoreActionDefinition {
  endpoint: string;
  titleKey: string;
  okTextKey: string;
  confirmTitleKey: string;
  confirmDescKey: string;
  progressKey: string;
  successKey: string;
  danger?: boolean;
}

const CORE_ACTIONS: Record<CoreActionId, CoreActionDefinition> = {
  stopXray: {
    endpoint: '/panel/api/server/stopXrayService',
    titleKey: 'pages.index.xrayStatus',
    okTextKey: 'pages.index.stopXray',
    confirmTitleKey: 'pages.index.stopXrayConfirmTitle',
    confirmDescKey: 'pages.index.stopXrayConfirmDesc',
    progressKey: 'pages.index.stopXrayInProgress',
    successKey: 'pages.xray.stopSuccess',
    danger: true,
  },
  restartXray: {
    endpoint: '/panel/api/server/restartXrayService',
    titleKey: 'pages.index.xrayStatus',
    okTextKey: 'pages.index.restartXray',
    confirmTitleKey: 'pages.xray.restartConfirmTitle',
    confirmDescKey: 'pages.xray.restartConfirmContent',
    progressKey: 'pages.index.restartXrayInProgress',
    successKey: 'pages.xray.restartSuccess',
  },
  startAllCores: {
    endpoint: '/panel/api/server/startAllCores',
    titleKey: 'pages.index.startAllCores',
    okTextKey: 'pages.index.startAllCores',
    confirmTitleKey: 'pages.index.startAllCoresConfirmTitle',
    confirmDescKey: 'pages.index.startAllCoresConfirmDesc',
    progressKey: 'pages.index.startAllCoresInProgress',
    successKey: 'pages.index.startAllCoresSuccess',
  },
  restartAllCores: {
    endpoint: '/panel/api/server/restartAllCores',
    titleKey: 'pages.index.restartAllCores',
    okTextKey: 'pages.index.restartAllCores',
    confirmTitleKey: 'pages.index.restartAllCoresConfirmTitle',
    confirmDescKey: 'pages.index.restartAllCoresConfirmDesc',
    progressKey: 'pages.index.restartAllCoresInProgress',
    successKey: 'pages.index.restartAllCoresSuccess',
  },
};

interface ActionFeedback {
  phase: ActionProgressPhase;
  title: string;
  message: string;
}

export default function IndexPage() {
  const { t } = useTranslation();
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const { status, fetched, fetchError, refresh } = useStatusQuery();
  const { isMobile } = useMediaQuery();
  const [messageApi, messageContextHolder] = message.useMessage();
  const [modal, modalContextHolder] = Modal.useModal();
  useEffect(() => { setMessageInstance(messageApi); }, [messageApi]);

  const [accessLogEnable, setAccessLogEnable] = useState(false);
  const [devChannelEnable, setDevChannelEnable] = useState(false);
  const [securityOpen, setSecurityOpen] = useState(false);
  const [securitySummary, setSecuritySummary] = useState<SecuritySnapshot | null>(null);
  const [securityToggling, setSecurityToggling] = useState(false);
  const [panelUpdateInfo, setPanelUpdateInfo] = useState<PanelUpdateInfo>({
    currentVersion: '',
    latestVersion: '',
    updateAvailable: false,
  });

  const basePath = window.X_UI_BASE_PATH || '';

  const [showIp, setShowIp] = useState(false);
  const [autoGeoLookup, setAutoGeoLookup] = useState(() => localStorage.getItem('autoGeoLookup') === '1');
  const [logsOpen, setLogsOpen] = useState(false);
  const [backupOpen, setBackupOpen] = useState(false);
  const [panelUpdateOpen, setPanelUpdateOpen] = useState(false);

  const [xrayLogsOpen, setXrayLogsOpen] = useState(false);
  const [versionOpen, setVersionOpen] = useState(false);
  const [swapOpen, setSwapOpen] = useState(false);
  const [swapRestartOpen, setSwapRestartOpen] = useState(false);
  const [configTextOpen, setConfigTextOpen] = useState(false);
  const [configText, setConfigText] = useState('');
  const [loading, setLoading] = useState(false);
  const [loadingTip, setLoadingTip] = useState(t('loading'));
  const [actionFeedback, setActionFeedback] = useState<ActionFeedback | null>(null);

  const refreshSecuritySummary = useCallback(async () => {
    const msg = await HttpUtil.get<SecuritySnapshot>(
      '/panel/api/server/securityStatus',
      undefined,
      { silent: true },
    );
    if (msg?.success && msg.obj) setSecuritySummary(msg.obj);
  }, []);

  useEffect(() => {
    void refreshSecuritySummary();
    const timer = window.setInterval(() => {
      void refreshSecuritySummary();
    }, 30000);
    return () => window.clearInterval(timer);
  }, [refreshSecuritySummary]);

  useEffect(() => {
    HttpUtil.post<{ accessLogEnable?: boolean; devChannelEnable?: boolean }>(
      '/panel/api/setting/defaultSettings',
    ).then((msg) => {
      if (msg?.success && msg.obj) {
        setAccessLogEnable(!!msg.obj.accessLogEnable);
        setDevChannelEnable(!!msg.obj.devChannelEnable);
      }
    });
    HttpUtil.get<PanelUpdateInfo>('/panel/api/server/getPanelUpdateInfo').then((msg) => {
      if (msg?.success && msg.obj) setPanelUpdateInfo(msg.obj);
    });
  }, []);

  const displayVersion = useMemo(
    () => window.X_UI_CUR_VER || panelUpdateInfo.currentVersion || '?',
    [panelUpdateInfo.currentVersion],
  );

  const setBusy = useCallback(
    ({ busy, tip }: { busy: boolean; tip?: string }) => {
      setLoading(busy);
      if (tip) setLoadingTip(tip);
    },
    [],
  );

  const executeCoreAction = useCallback(
    async (actionId: CoreActionId) => {
      const def = CORE_ACTIONS[actionId];
      const title = t(def.titleKey);
      setActionFeedback({ phase: 'loading', title, message: t(def.progressKey) });
      const msg = await HttpUtil.post(def.endpoint, undefined, { silent: true });
      if (!msg?.success) {
        setActionFeedback(null);
        messageApi.error(msg?.msg || t('somethingWentWrong'));
        return;
      }
      await refresh();
      setActionFeedback({ phase: 'success', title, message: t(def.successKey) });
      await PromiseUtil.sleep(1400);
      setActionFeedback(null);
    },
    [messageApi, refresh, t],
  );

  const requestCoreAction = useCallback(
    (actionId: CoreActionId) => {
      const def = CORE_ACTIONS[actionId];
      modal.confirm({
        title: t(def.confirmTitleKey),
        content: t(def.confirmDescKey),
        okText: t(def.okTextKey),
        cancelText: t('cancel'),
        okButtonProps: def.danger ? { danger: true } : undefined,
        onOk: () => {
          void executeCoreAction(actionId);
        },
      });
    },
    [executeCoreAction, modal, t],
  );

  const stopXray = useCallback(() => requestCoreAction('stopXray'), [requestCoreAction]);

  const restartXray = useCallback(() => requestCoreAction('restartXray'), [requestCoreAction]);

  const startAllCores = useCallback(() => requestCoreAction('startAllCores'), [requestCoreAction]);

  const restartAllCores = useCallback(() => requestCoreAction('restartAllCores'), [requestCoreAction]);

  const handleSwapSaved = useCallback(() => {
    void refresh();
    setSwapRestartOpen(true);
  }, [refresh]);

  const confirmSwapRestart = useCallback(async () => {
    setSwapRestartOpen(false);
    await executeCoreAction('restartAllCores');
  }, [executeCoreAction]);

  const toggleSecurityMonitor = useCallback(async (enabled: boolean) => {
    if (!securitySummary) return;
    setSecurityToggling(true);
    try {
      const msg = await HttpUtil.post<SecuritySnapshot>(
        '/panel/api/server/securityConfig',
        {
          enabled,
          autoBlock: securitySummary.autoBlock,
          panelRequestThreshold: securitySummary.panelRequestThreshold,
          connectionThreshold: securitySummary.connectionThreshold,
          synRecvThreshold: securitySummary.synRecvThreshold,
        },
        { headers: { 'Content-Type': 'application/json' } },
      );
      if (msg?.success) await refreshSecuritySummary();
    } finally {
      setSecurityToggling(false);
    }
  }, [refreshSecuritySummary, securitySummary]);

  function openPanelVersion() {
    setPanelUpdateOpen(true);
  }

  async function handleChannelChange(dev: boolean) {
    const res = await HttpUtil.post('/panel/api/server/setUpdateChannel', { dev });
    if (!res?.success) return;
    setDevChannelEnable(dev);
    const msg = await HttpUtil.get<PanelUpdateInfo>('/panel/api/server/getPanelUpdateInfo');
    if (msg?.success && msg.obj) setPanelUpdateInfo(msg.obj);
  }

  function openTelegram() {
    window.open('https://t.me/bettercallakbar', '_blank', 'noopener,noreferrer');
  }

  async function openConfig() {
    setLoading(true);
    try {
      const msg = await HttpUtil.get('/panel/api/server/getConfigJson');
      if (!msg?.success) return;
      setConfigText(JSON.stringify(msg.obj, null, 2));
      setConfigTextOpen(true);
    } finally {
      setLoading(false);
    }
  }

  async function copyConfig() {
    const ok = await ClipboardManager.copyText(configText || '');
    if (ok) messageApi.success('Copied');
  }

  function downloadConfig() {
    FileManager.downloadTextFile(configText, 'config.json');
  }

  const pageClass = `index-page ${isDark ? 'is-dark' : ''} ${isUltra ? 'is-ultra' : ''}`.trim();

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      {modalContextHolder}
      <Layout className={pageClass}>

        <Layout className="content-shell">
          <Layout.Content className="content-area">
            <Spin
              spinning={loading || !fetched}
              delay={200}
              description={loading ? loadingTip : t('loading')}
              size="large"
            >
              {!fetched ? (
                <div className="loading-spacer" />
              ) : fetchError ? (
                <Result
                  status="error"
                  title={t('somethingWentWrong')}
                  subTitle={fetchError}
                  extra={<Button type="primary" onClick={refresh}>{t('refresh')}</Button>}
                />
              ) : (
                <Row gutter={[isMobile ? 8 : 16, 12]}>
                  <Col span={24}>
                    <StatusCard status={status} isMobile={isMobile} onEditSwap={() => setSwapOpen(true)} />
                  </Col>

                  <Col xs={24} lg={24}>
                    <XrayStatusCard
                      status={status}
                      isMobile={isMobile}
                      accessLogEnable={accessLogEnable}
                      onStopXray={stopXray}
                      onRestartXray={restartXray}
                      onStartAllCores={startAllCores}
                      onRestartAllCores={restartAllCores}
                      onOpenXrayLogs={() => setXrayLogsOpen(true)}
                      onOpenLogs={() => setLogsOpen(true)}
                      onOpenVersionSwitch={() => setVersionOpen(true)}
                    />
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card
                      title={t('menu.link')}
                      hoverable
                      actions={[
                        <Space className="action" key="logs" role="button" tabIndex={0} aria-label={t('pages.index.logs')} onClick={() => setLogsOpen(true)} onKeyDown={activateOnKey(() => setLogsOpen(true))}>
                          <BarsOutlined />
                          {!isMobile && <span>{t('pages.index.logs')}</span>}
                        </Space>,
                        <Space className="action" key="config" role="button" tabIndex={0} aria-label={t('pages.index.config')} onClick={openConfig} onKeyDown={activateOnKey(openConfig)}>
                          <ControlOutlined />
                          {!isMobile && <span>{t('pages.index.config')}</span>}
                        </Space>,
                        <Space className="action" key="backup" role="button" tabIndex={0} aria-label={t('pages.index.backupTitle')} onClick={() => setBackupOpen(true)} onKeyDown={activateOnKey(() => setBackupOpen(true))}>
                          <CloudServerOutlined />
                          {!isMobile && <span>{t('pages.index.backupTitle')}</span>}
                        </Space>,
                      ]}
                    />
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card
                      title={
                        <Space>
                          <span className="bettercallakbar-brand-text">bettercallakbar</span>
                          {isMobile && displayVersion && (
                            <Tag color={panelUpdateInfo.updateAvailable ? 'orange' : 'green'}>
                              {panelUpdateInfo.updateAvailable
                                ? formatPanelVersion(panelUpdateInfo.latestVersion)
                                : formatPanelVersion(displayVersion)}
                            </Tag>
                          )}
                        </Space>
                      }
                      hoverable
                      actions={[
                        <Space
                          className="action"
                          key="tg"
                          role="button"
                          tabIndex={0}
                          aria-label="@bettercallakbar"
                          onClick={openTelegram}
                          onKeyDown={activateOnKey(openTelegram)}
                        >
                          <TelegramFilled className="tg-icon" aria-hidden="true" />
                          {!isMobile && <span>@bettercallakbar</span>}
                        </Space>,
                        <Space
                          key="panel-version"
                          className={`action ${panelUpdateInfo.updateAvailable ? 'action-update' : ''}`}
                          role="button"
                          tabIndex={0}
                          aria-label={t('pages.index.updatePanel')}
                          onClick={openPanelVersion}
                          onKeyDown={activateOnKey(openPanelVersion)}
                        >
                          <CloudDownloadOutlined />
                          {!isMobile && (
                            <span>
                              {panelUpdateInfo.updateAvailable
                                ? `${t('update')} ${formatPanelVersion(panelUpdateInfo.latestVersion)}`
                                : formatPanelVersion(displayVersion)}
                            </span>
                          )}
                        </Space>,
                      ]}
                    />
                  </Col>



                  <Col xs={24} lg={24}>
                    <Card title={t('pages.index.operationHours')} hoverable>
                      <Row gutter={isMobile ? [8, 8] : 0}>
                        <Col span={12}>
                          <Statistic
                            title="Xray"
                            value={TimeFormatter.formatSecond(status.appStats.uptime)}
                            prefix={<ThunderboltOutlined />}
                          />
                        </Col>
                        <Col span={12}>
                          <Statistic
                            title="OS"
                            value={TimeFormatter.formatSecond(status.uptime)}
                            prefix={<DesktopOutlined />}
                          />
                        </Col>
                      </Row>
                    </Card>
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card title={t('usage')} hoverable>
                      <Row gutter={isMobile ? [8, 8] : 0}>
                        <Col span={12}>
                          <Statistic
                            title={t('pages.index.memory')}
                            value={SizeFormatter.sizeFormat(status.appStats.mem)}
                            prefix={<DatabaseOutlined />}
                          />
                        </Col>
                        <Col span={12}>
                          <Statistic
                            title={t('pages.index.threads')}
                            value={status.appStats.threads}
                            prefix={<ForkOutlined />}
                          />
                        </Col>
                      </Row>
                    </Card>
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card title={t('pages.index.overallSpeed')} hoverable>
                      <Row gutter={isMobile ? [8, 8] : 0}>
                        <Col span={12}>
                          <Statistic
                            title={t('pages.index.upload')}
                            value={SizeFormatter.sizeFormat(status.netIO.up)}
                            prefix={<ArrowUpOutlined />}
                            suffix="/s"
                          />
                        </Col>
                        <Col span={12}>
                          <Statistic
                            title={t('pages.index.download')}
                            value={SizeFormatter.sizeFormat(status.netIO.down)}
                            prefix={<ArrowDownOutlined />}
                            suffix="/s"
                          />
                        </Col>
                      </Row>
                    </Card>
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card title={t('pages.index.totalData')} hoverable>
                      <Row gutter={isMobile ? [8, 8] : 0}>
                        <Col span={12}>
                          <Statistic
                            title={t('pages.index.sent')}
                            value={SizeFormatter.sizeFormat(status.netTraffic.sent)}
                            prefix={<CloudUploadOutlined />}
                          />
                        </Col>
                        <Col span={12}>
                          <Statistic
                            title={t('pages.index.received')}
                            value={SizeFormatter.sizeFormat(status.netTraffic.recv)}
                            prefix={<CloudDownloadOutlined />}
                          />
                        </Col>
                      </Row>
                    </Card>
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card title={t('pages.index.regionLookupTitle')} hoverable>
                      <Space>
                        <Switch checked={autoGeoLookup} onChange={(v) => { setAutoGeoLookup(v); localStorage.setItem('autoGeoLookup', v ? '1' : '0'); }} />
                        <span>{t('pages.index.regionLookupHint')}</span>
                      </Space>
                    </Card>
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card
                      title={t('pages.index.ipAddresses')}
                      hoverable
                      extra={
                        <Tooltip
                          title={t('pages.index.toggleIpVisibility')}
                          placement={isMobile ? 'topRight' : 'top'}
                        >
                          {showIp ? (
                            <EyeOutlined
                              className="ip-toggle-icon"
                              role="button"
                              tabIndex={0}
                              aria-label={t('pages.index.toggleIpVisibility')}
                              onClick={() => setShowIp(false)}
                              onKeyDown={activateOnKey(() => setShowIp(false))}
                            />
                          ) : (
                            <EyeInvisibleOutlined
                              className="ip-toggle-icon"
                              role="button"
                              tabIndex={0}
                              aria-label={t('pages.index.toggleIpVisibility')}
                              onClick={() => setShowIp(true)}
                              onKeyDown={activateOnKey(() => setShowIp(true))}
                            />
                          )}
                        </Tooltip>
                      }
                    >
                      <Row className={showIp ? 'ip-visible' : 'ip-hidden'} gutter={isMobile ? [8, 8] : 0}>
                        <Col span={isMobile ? 24 : 12}>
                          <Statistic
                            title="IPv4"
                            value={status.publicIP.ipv4}
                            prefix={<GlobalOutlined />}
                          />
                        </Col>
                        <Col span={isMobile ? 24 : 12}>
                          <Statistic
                            title="IPv6"
                            value={status.publicIP.ipv6}
                            prefix={<GlobalOutlined />}
                          />
                        </Col>
                      </Row>
                    </Card>
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card
                      title={(
                        <Space>
                          <SafetyOutlined />
                          <span>{t('pages.index.securityTitle')}</span>
                        </Space>
                      )}
                      hoverable
                      extra={
                        <Tooltip title={t('pages.index.securityEnabledHint')}>
                          <Switch
                            size="small"
                            checked={!!securitySummary?.enabled}
                            loading={securityToggling}
                            disabled={!securitySummary}
                            aria-label={t('pages.index.securityEnabled')}
                            onChange={toggleSecurityMonitor}
                          />
                        </Tooltip>
                      }
                      actions={[
                        <Space
                          className="action"
                          key="security"
                          role="button"
                          tabIndex={0}
                          aria-label={t('pages.index.securityOpen')}
                          onClick={() => setSecurityOpen(true)}
                          onKeyDown={activateOnKey(() => setSecurityOpen(true))}
                        >
                          <SafetyOutlined />
                          {!isMobile && <span>{t('pages.index.securityOpen')}</span>}
                        </Space>,
                      ]}
                    >
                      <Row gutter={isMobile ? [8, 8] : 0}>
                        <Col span={8}>
                          <Statistic
                            title={t('pages.index.securityFlagged')}
                            value={securitySummary?.flagged.length ?? 0}
                            prefix={<WarningOutlined />}
                            valueStyle={
                              securitySummary && securitySummary.flagged.length > 0
                                ? { color: 'var(--ant-color-warning)' }
                                : undefined
                            }
                          />
                        </Col>
                        <Col span={8}>
                          <Statistic
                            title={t('pages.index.securityBlocked')}
                            value={securitySummary?.blocked.length ?? 0}
                            prefix={<StopOutlined />}
                          />
                        </Col>
                        <Col span={8}>
                          <Statistic
                            title={t('pages.index.securityEnabled')}
                            value={
                              securitySummary?.enabled
                                ? t('pages.index.securityActive')
                                : t('pages.index.securityInactive')
                            }
                            valueStyle={
                              securitySummary && !securitySummary.enabled
                                ? { color: 'var(--ant-color-text-tertiary)' }
                                : undefined
                            }
                          />
                        </Col>
                      </Row>
                    </Card>
                  </Col>

                  <Col xs={24} lg={24}>
                    <Card title={t('pages.index.connectionCount')} hoverable>
                      <Row gutter={isMobile ? [8, 8] : 0}>
                        <Col span={12}>
                          <Statistic
                            title="TCP"
                            value={status.tcpCount}
                            prefix={<SwapOutlined />}
                          />
                        </Col>
                        <Col span={12}>
                          <Statistic
                            title="UDP"
                            value={status.udpCount}
                            prefix={<SwapOutlined />}
                          />
                        </Col>
                      </Row>
                    </Card>
                  </Col>
                </Row>
              )}
            </Spin>
          </Layout.Content>
        </Layout>

        <LazyMount when={panelUpdateOpen}>
          <PanelUpdateModal
            open={panelUpdateOpen}
            info={panelUpdateInfo}
            devChannelEnable={devChannelEnable}
            onChannelChange={handleChannelChange}
            onClose={() => setPanelUpdateOpen(false)}
            onBusy={setBusy}
          />
        </LazyMount>
        <LazyMount when={logsOpen}>
          <LogModal open={logsOpen} onClose={() => setLogsOpen(false)} />
        </LazyMount>
        <LazyMount when={backupOpen}>
          <BackupModal
            open={backupOpen}
            basePath={basePath}
            onClose={() => setBackupOpen(false)}
          />
        </LazyMount>

        <LazyMount when={xrayLogsOpen}>
          <XrayLogModal open={xrayLogsOpen} onClose={() => setXrayLogsOpen(false)} />
        </LazyMount>
        <LazyMount when={versionOpen}>
          <VersionModal
            open={versionOpen}
            status={status}
            onClose={() => setVersionOpen(false)}
            onBusy={setBusy}
          />
        </LazyMount>
        <LazyMount when={securityOpen}>
          <SecurityModal
            open={securityOpen}
            onClose={() => {
              setSecurityOpen(false);
              void refreshSecuritySummary();
            }}
            onChanged={refreshSecuritySummary}
          />
        </LazyMount>

        <ActionProgressModal
          open={!!actionFeedback}
          phase={actionFeedback?.phase ?? 'loading'}
          title={actionFeedback?.title ?? ''}
          message={actionFeedback?.message ?? ''}
        />
        <SwapModal
          open={swapOpen}
          onClose={() => setSwapOpen(false)}
          onSaved={handleSwapSaved}
        />
        <Modal
          open={swapRestartOpen}
          title={t('pages.index.swapRestartTitle')}
          okText={t('pages.index.swapRestartNow')}
          cancelText={t('pages.index.swapRestartLater')}
          onOk={confirmSwapRestart}
          onCancel={() => setSwapRestartOpen(false)}
        >
          <p>{t('pages.index.swapRestartDesc')}</p>
        </Modal>

        <LazyMount when={configTextOpen}>
          <Modal
            open={configTextOpen}
            title={t('pages.index.config')}
            width={isMobile ? '100%' : 900}
            style={isMobile
              ? { top: 20, maxWidth: 'calc(100vw - 16px)' }
              : { top: 20 }}
            onCancel={() => setConfigTextOpen(false)}
            footer={[
              <Button
                key="download"
                onClick={downloadConfig}
                size={isMobile ? 'small' : 'middle'}
                icon={<CloudDownloadOutlined />}
              >
                {isMobile ? 'Download' : 'config.json'}
              </Button>,
              <Button
                key="copy"
                type="primary"
                onClick={copyConfig}
                size={isMobile ? 'small' : 'middle'}
                icon={<CopyOutlined />}
              >
                Copy
              </Button>,
            ]}
          >
            <JsonEditor
              value={configText}
              onChange={setConfigText}
              minHeight={isMobile ? '300px' : 'calc(100vh - 220px)'}
              maxHeight={isMobile ? '70vh' : 'calc(100vh - 220px)'}
              readOnly
            />
          </Modal>
        </LazyMount>
      </Layout>
    </ConfigProvider>
  );
}
