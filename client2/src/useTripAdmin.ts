import { onBeforeUnmount, ref, type Ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { json } from './api'
import { eventPath, type AdminChoices } from './tripAdmin'
import { useSession } from './session'

export function useTripAdmin(dirty: Ref<boolean>) {
  const session = useSession()
  const saving = ref(false)
  const controller = new AbortController()
  const choices = useQuery({
    queryKey: ['event-choices', session.user!.user_id],
    queryFn: ({ signal }) => json<AdminChoices>(eventPath + '/choices', signal),
    staleTime: 0,
  })
  onBeforeRouteLeave(() => !saving.value && (!dirty.value || window.confirm('Discard your unsaved trip changes?')))
  function warn(event: BeforeUnloadEvent) {
    if (saving.value || dirty.value) event.preventDefault()
  }
  window.addEventListener('beforeunload', warn)
  onBeforeUnmount(() => {
    controller.abort()
    window.removeEventListener('beforeunload', warn)
  })
  return { choices, saving, signal: controller.signal }
}
