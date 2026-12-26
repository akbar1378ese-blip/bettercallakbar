import { useTranslation } from 'react-i18next';
import { Button, Card, Col, Progress, Row, Tooltip } from 'antd';
import { AreaChartOutlined, EditOutlined } from '@ant-design/icons';

import { CPUFormatter, SizeFormatter } from '@/utils';
import { useTheme } from '@/hooks/useTheme';
import type { Status } from '@/models/status';
import './StatusCard.css';

interface StatusCardProps {
  status: Status;
  isMobile: boolean;
  onEditSwap?: () => void;
}

export default function StatusCard({ status, isMobile, onEditSwap }: StatusCardProps) {
  const { t } = useTranslation();
  const { isDark, isUltra } = useTheme();
  const gaugeSize = isMobile ? 60 : 90;
  const strokeWidth = isMobile ? 7 : 5;
  const railColor = isDark
    ? isUltra ? 'rgba(255, 255, 255, 0.1)' : 'rgba(255, 255, 255, 0.16)'
    : 'rgba(0, 0, 0, 0.08)';
  const gaugeColor = (fallback: string, ultraShade: string) => (isUltra ? ultraShade : fallback);

  return (
    <Card hoverable className="status-card">
      <Row gutter={[0, isMobile ? 16 : 0]}>
        <Col xs={24} md={12}>
          <Row>
            <Col span={12} className="text-center">
              <Progress
                type="dashboard"
                status="normal"
                strokeColor={gaugeColor(status.cpu.color, '#d4d4d4')}
                railColor={railColor}
                strokeWidth={strokeWidth}
                percent={status.cpu.percent}
                size={gaugeSize}
              />
              <div>
                <b>{t('pages.index.cpu')}:</b> {CPUFormatter.cpuCoreFormat(status.cpuCores)}
                <Tooltip
                  title={
                    <>
                      <div>
                        <b>{t('pages.index.logicalProcessors')}:</b> {status.logicalPro}
                      </div>
                      <div>
                        <b>{t('pages.index.frequency')}:</b>{' '}
                        {CPUFormatter.cpuSpeedFormat(status.cpuSpeedMhz)}
                      </div>
                    </>
                  }
                >
                  <AreaChartOutlined />
                </Tooltip>
              </div>
            </Col>

            <Col span={12} className="text-center">
              <Progress
                type="dashboard"
                status="normal"
                strokeColor={gaugeColor(status.mem.color, '#bdbdbd')}
                railColor={railColor}
                strokeWidth={strokeWidth}
                percent={status.mem.percent}
                size={gaugeSize}
              />
              <div>
                <b>{t('pages.index.memory')}:</b> {SizeFormatter.sizeFormat(status.mem.current)} /{' '}
                {SizeFormatter.sizeFormat(status.mem.total)}
              </div>
            </Col>
          </Row>
        </Col>

        <Col xs={24} md={12}>
          <Row>
            <Col span={12} className="text-center">
              <Progress
                type="dashboard"
                status="normal"
                strokeColor={gaugeColor(status.swap.color, '#a3a3a3')}
                railColor={railColor}
                strokeWidth={strokeWidth}
                percent={status.swap.percent}
                size={gaugeSize}
              />
              <div>
                <b>{t('pages.index.swap')}:</b> {SizeFormatter.sizeFormat(status.swap.current)} /{' '}
                {SizeFormatter.sizeFormat(status.swap.total)}
                {onEditSwap && (
                  <Tooltip title={t('pages.index.swapEdit')}>
                    <Button
                      type="text"
                      size="small"
                      aria-label={t('pages.index.swapEdit')}
                      icon={<EditOutlined />}
                      onClick={onEditSwap}
                      style={{ marginInlineStart: 4 }}
                    />
                  </Tooltip>
                )}
              </div>
            </Col>

            <Col span={12} className="text-center">
              <Progress
                type="dashboard"
                status="normal"
                strokeColor={gaugeColor(status.disk.color, '#8a8a8a')}
                railColor={railColor}
                strokeWidth={strokeWidth}
                percent={status.disk.percent}
                size={gaugeSize}
              />
              <div>
                <b>{t('pages.index.storage')}:</b> {SizeFormatter.sizeFormat(status.disk.current)} /{' '}
                {SizeFormatter.sizeFormat(status.disk.total)}
              </div>
            </Col>
          </Row>
        </Col>
      </Row>
    </Card>
  );
}
