import { useTranslation } from 'react-i18next';
import { Input, InputNumber, Select, Switch } from 'antd';

import { FormField } from '@/components/form/rhf';
import { OPENVPN_AUTH_DIGESTS, OPENVPN_CIPHERS } from '@/schemas/protocols/inbound/openvpn';

export default function OpenvpnFields() {
  const { t } = useTranslation();
  return (
    <>
      <FormField
        name={['settings', 'ovpnProtocol']}
        label={t('pages.inbounds.form.openvpnProtocol')}
        tooltip={t('pages.inbounds.form.openvpnProtocolHint')}
      >
        <Select
          options={[
            { value: 'udp', label: 'UDP' },
            { value: 'tcp', label: 'TCP' },
          ]}
        />
      </FormField>
      <FormField name={['settings', 'cipher']} label={t('pages.inbounds.form.openvpnCipher')}>
        <Select
          options={OPENVPN_CIPHERS.map((value) => ({ value, label: value }))}
        />
      </FormField>
      <FormField name={['settings', 'auth']} label={t('pages.inbounds.form.openvpnAuth')}>
        <Select
          options={OPENVPN_AUTH_DIGESTS.map((value) => ({ value, label: value }))}
        />
      </FormField>
      <FormField
        name={['settings', 'network']}
        label={t('pages.inbounds.form.openvpnNetwork')}
        tooltip={t('pages.inbounds.form.openvpnNetworkHint')}
      >
        <Input placeholder="10.8.0.0" />
      </FormField>
      <FormField name={['settings', 'mask']} label={t('pages.inbounds.form.openvpnMask')}>
        <Input placeholder="255.255.255.0" />
      </FormField>
      <FormField name={['settings', 'dns']} label={t('pages.inbounds.form.openvpnDns')}>
        <Input placeholder="1.1.1.1,8.8.8.8" />
      </FormField>
      <FormField name={['settings', 'mtu']} label={t('pages.inbounds.form.openvpnMtu')}>
        <InputNumber min={576} max={9000} placeholder="1500" style={{ width: '100%' }} />
      </FormField>
      <FormField
        name={['settings', 'redirectGateway']}
        label={t('pages.inbounds.form.openvpnRedirectGateway')}
        tooltip={t('pages.inbounds.form.openvpnRedirectGatewayHint')}
        valueProp="checked"
      >
        <Switch />
      </FormField>
      <FormField
        name={['settings', 'pushRoutes']}
        label={t('pages.inbounds.form.openvpnPushRoutes')}
        tooltip={t('pages.inbounds.form.openvpnPushRoutesHint')}
      >
        <Input.TextArea rows={3} placeholder="192.168.0.0 255.255.255.0" />
      </FormField>
      <FormField
        name={['settings', 'egressInterface']}
        label={t('pages.inbounds.form.openvpnEgressInterface')}
        tooltip={t('pages.inbounds.form.openvpnEgressInterfaceHint')}
      >
        <Input placeholder="xray0" />
      </FormField>
    </>
  );
}
