import { ref } from 'vue'
import request from '../api/request'

export const guestEnabled = ref(false)

let checkedAt = 0
let pending: Promise<boolean> | null = null

/** 读取后台“匿名使用”开关（GET /ai/setting/public 为匿名接口） */
export async function checkGuestEnabled(force = false): Promise<boolean> {
  if (!force && checkedAt > 0 && Date.now() - checkedAt < 30000) {
    return guestEnabled.value
  }
  if (pending) return pending
  pending = (async () => {
    try {
      const res: any = await request.get('/ai/setting/public')
      guestEnabled.value = String(res?.guest_enabled || '0') === '1'
      checkedAt = Date.now()
      return guestEnabled.value
    } catch {
      return guestEnabled.value
    } finally {
      pending = null
    }
  })()
  return pending
}

export function resetGuestCheck(): void {
  checkedAt = 0
  pending = null
}
