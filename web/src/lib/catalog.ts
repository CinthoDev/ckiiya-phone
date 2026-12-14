import { api, type Extension, type IVR, type Queue, type RingGroup } from './api'
import { usePoll } from '../components/ui'
import type { Catalog } from '../components/phone'

/** Everything a destination can point at, for pickers and labels. */
export function useCatalog(deps: unknown[] = []) {
  return usePoll<Catalog>(async () => {
    const [exts, groups, queues, ivrs] = await Promise.all([
      api.get<Extension[]>('/api/extensions'), api.get<RingGroup[]>('/api/ringgroups'),
      api.get<Queue[]>('/api/queues'), api.get<IVR[]>('/api/ivrs'),
    ])
    return { exts, groups, queues, ivrs }
  }, 0, deps)
}
