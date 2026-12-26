import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, message, Modal } from 'antd';
import { DownloadOutlined, UploadOutlined } from '@ant-design/icons';

import { HttpUtil, PromiseUtil } from '@/utils';
import ActionProgressModal from '@/components/feedback/ActionProgressModal';
import type { ActionProgressPhase } from '@/components/feedback/ActionProgressModal';
import './BackupModal.css';

interface ActionFeedback {
  phase: ActionProgressPhase;
  title: string;
  message: string;
}

interface BackupModalProps {
  open: boolean;
  basePath: string;
  onClose: () => void;
}

export default function BackupModal({ open, basePath: _basePath, onClose }: BackupModalProps) {
  const { t } = useTranslation();
  const [messageApi, messageContextHolder] = message.useMessage();
  const [feedback, setFeedback] = useState<ActionFeedback | null>(null);
  const isPostgres = window.X_UI_DB_TYPE === 'postgres';

  function exportDb() {
    window.location.href = (window.X_UI_BASE_PATH || '') + 'panel/api/server/getDb';
  }

  function exportMigration() {
    window.location.href = (window.X_UI_BASE_PATH || '') + 'panel/api/server/getMigration';
  }

  function importDb() {
    const fileInput = document.createElement('input');
    fileInput.type = 'file';
    fileInput.accept = '.dump,.db';
    fileInput.addEventListener('change', async (e) => {
      const dbFile = (e.target as HTMLInputElement).files?.[0];
      if (!dbFile) return;

      const formData = new FormData();
      formData.append('db', dbFile);

      const importTitle = t('pages.index.importDatabase');
      setFeedback({
        phase: 'loading',
        title: importTitle,
        message: t('pages.index.importDatabaseInProgress'),
      });

      const upload = await HttpUtil.post('/panel/api/server/importDB', formData, {
        headers: { 'Content-Type': 'multipart/form-data' },
        silent: true,
      });
      if (!upload?.success) {
        setFeedback(null);
        messageApi.error(upload?.msg || t('pages.index.importDatabaseError'));
        return;
      }

      const restartTitle = t('pages.settings.restartPanel');
      setFeedback({
        phase: 'loading',
        title: restartTitle,
        message: t('pages.settings.restartPanelInProgress'),
      });
      const restart = await HttpUtil.post('/panel/api/setting/restartPanel', undefined, { silent: true });
      if (!restart?.success) {
        setFeedback(null);
        messageApi.error(restart?.msg || t('somethingWentWrong'));
        return;
      }

      await PromiseUtil.sleep(5000);
      setFeedback({
        phase: 'success',
        title: restartTitle,
        message: t('pages.settings.restartPanelSuccess'),
      });
      await PromiseUtil.sleep(1500);
      window.location.reload();
    });
    fileInput.click();
  }

  return (
    <>
      {messageContextHolder}
      <Modal
        open={open}
        title={t('pages.index.backupTitle')}
        footer={null}
        onCancel={onClose}
        maskClosable={!feedback}
        closable={!feedback}
      >
        {isPostgres && (
          <div className="backup-description" style={{ marginBottom: 16 }}>
            {t('pages.index.backupPostgresNote')}
          </div>
        )}
        <div className="backup-list">
          <div className="backup-item">
            <div className="backup-meta">
              <div className="backup-title">{t('pages.index.exportDatabase')}</div>
              <div className="backup-description">
                {isPostgres ? t('pages.index.exportDatabasePgDesc') : t('pages.index.exportDatabaseDesc')}
              </div>
            </div>
            <Button type="primary" aria-label={t('pages.index.exportDatabase')} onClick={exportDb} icon={<DownloadOutlined />} />
          </div>

          {isPostgres && (
            <div className="backup-item">
              <div className="backup-meta">
                <div className="backup-title">{t('pages.index.migrationDownload')}</div>
                <div className="backup-description">{t('pages.index.migrationDownloadPgDesc')}</div>
              </div>
              <Button type="primary" aria-label={t('pages.index.migrationDownload')} onClick={exportMigration} icon={<DownloadOutlined />} />
            </div>
          )}

          <div className="backup-item">
            <div className="backup-meta">
              <div className="backup-title">{t('pages.index.importDatabase')}</div>
              <div className="backup-description">
                {isPostgres ? t('pages.index.importDatabasePgDesc') : t('pages.index.importDatabaseDesc')}
              </div>
            </div>
            <Button type="primary" aria-label={t('pages.index.importDatabase')} onClick={importDb} icon={<UploadOutlined />} />
          </div>
        </div>
      </Modal>
      <ActionProgressModal
        open={!!feedback}
        phase={feedback?.phase ?? 'loading'}
        title={feedback?.title ?? ''}
        message={feedback?.message ?? ''}
      />
    </>
  );
}
