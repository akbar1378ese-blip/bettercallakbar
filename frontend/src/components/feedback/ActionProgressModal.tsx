import { Modal, Spin } from 'antd';
import { CheckCircleFilled } from '@ant-design/icons';

import './ActionProgressModal.css';

export type ActionProgressPhase = 'loading' | 'success';

interface ActionProgressModalProps {
  open: boolean;
  phase: ActionProgressPhase;
  title: string;
  message: string;
}

export default function ActionProgressModal({
  open,
  phase,
  title,
  message,
}: ActionProgressModalProps) {
  return (
    <Modal
      open={open}
      title={title}
      footer={null}
      closable={false}
      maskClosable={false}
      keyboard={false}
      centered
      width={380}
      zIndex={1200}
      className="action-progress-modal"
    >
      <div
        className={`action-progress-content is-${phase}`}
        role="status"
        aria-live="polite"
        aria-busy={phase === 'loading'}
      >
        <div className="action-progress-icon" aria-hidden="true">
          {phase === 'success' ? <CheckCircleFilled /> : <Spin size="large" />}
        </div>
        <div className="action-progress-message">{message}</div>
      </div>
    </Modal>
  );
}
