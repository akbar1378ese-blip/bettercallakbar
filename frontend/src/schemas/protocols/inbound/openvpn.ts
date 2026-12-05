import { z } from 'zod';

const optionalClearedInt = (schema: z.ZodNumber) =>
  z.preprocess((v) => (v == null ? undefined : v), schema.optional());

export const OpenvpnClientSchema = z.object({
  password: z.string().default(''),
  email: z.string().min(1),
  limitIp: z.number().int().min(0).default(0),
  totalGB: z.number().int().min(0).default(0),
  expiryTime: z.number().int().default(0),
  enable: z.boolean().default(true),
  tgId: z.union([z.number(), z.string()]).transform((v) => Number(v) || 0).default(0),
  subId: z.string().default(''),
  comment: z.string().default(''),
  reset: z.number().int().min(0).default(0),
  created_at: z.number().int().optional(),
  updated_at: z.number().int().optional(),
});
export type OpenvpnClient = z.infer<typeof OpenvpnClientSchema>;

export const OPENVPN_CIPHERS = [
  'AES-256-GCM',
  'AES-128-GCM',
  'CHACHA20-POLY1305',
  'AES-256-CBC',
  'AES-192-CBC',
  'AES-128-CBC',
] as const;

export const OPENVPN_AUTH_DIGESTS = [
  'SHA256',
  'SHA1',
  'SHA512',
  'MD5',
] as const;

export const OpenvpnInboundSettingsSchema = z.object({
  ovpnProtocol: z.enum(['udp', 'tcp']).default('udp'),
  cipher: z.string().default('AES-256-GCM'),
  auth: z.string().default('SHA256'),
  dns: z.string().default('1.1.1.1,8.8.8.8'),
  network: z.string().default('10.8.0.0'),
  mask: z.string().default('255.255.255.0'),
  mtu: optionalClearedInt(z.number().int().min(576).max(9000)),
  redirectGateway: z.boolean().default(true),
  pushRoutes: z.string().default(''),
  egressInterface: z.string().default(''),
  clients: z.array(OpenvpnClientSchema).default([]),
});
export type OpenvpnInboundSettings = z.infer<typeof OpenvpnInboundSettingsSchema>;
