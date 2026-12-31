import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { HttpUtil, Msg } from '@/utils';
import { parseMsg } from '@/utils/zodValidate';
import { keys } from '@/api/queryKeys';
import {
  ClientCleanupSettingsSchema,
  type ClientCleanupSettings,
} from '@/schemas/client';

const JSON_HEADERS = {
  headers: { 'Content-Type': 'application/json' },
} as const;

async function fetchClientCleanupSettings(): Promise<ClientCleanupSettings> {
  const msg = await HttpUtil.get('/panel/api/clients/cleanup', undefined, { silent: true });
  if (!msg?.success) throw new Error(msg?.msg || 'Failed to fetch client cleanup settings');
  const validated = parseMsg(msg, ClientCleanupSettingsSchema, 'clients/cleanup');
  return validated.obj ?? { enabled: true, delayDays: 5 };
}

export function useClientCleanup(enabledQuery: boolean) {
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: keys.settings.clientCleanup(),
    queryFn: fetchClientCleanupSettings,
    enabled: enabledQuery,
  });

  const toggleMut = useMutation({
    mutationFn: async (enabled: boolean): Promise<Msg<ClientCleanupSettings>> => {
      const raw = await HttpUtil.post(
        '/panel/api/clients/cleanup',
        { enabled },
        { ...JSON_HEADERS, silent: true },
      );
      return parseMsg(raw, ClientCleanupSettingsSchema, 'clients/cleanup');
    },
    onSuccess: (msg) => {
      if (msg?.success && msg.obj) {
        queryClient.setQueryData(keys.settings.clientCleanup(), msg.obj);
      }
    },
  });

  return {
    cleanupSettings: query.data,
    cleanupFetched: query.isFetched,
    cleanupFetching: query.isFetching,
    cleanupTogglePending: toggleMut.isPending,
    setCleanupEnabled: toggleMut.mutateAsync,
  };
}
