// Membership end dates are exclusive. Arithmetic stays in calendar days, including DST changes.
export function shiftDay(day: string, count: number) {
  const date = new Date(day + 'T00:00:00Z')
  date.setUTCDate(date.getUTCDate() + count)
  return date.toISOString().slice(0, 10)
}
export function cents(text: string): number | null {
  const match = /^(\d{1,12})(?:\.(\d{1,2}))?$/.exec(text.trim())
  if (!match) return null
  return Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'))
}
export interface Summary { active: boolean; eligible: boolean; covered_until: string | null }
export interface Application extends Period {
  id: number; user_id: number; cycle_id: number; version: number; name: string
  status: 'pending' | 'approved' | 'declined' | 'expired'; reason: string
  requested_at: string; decided_at: string | null; reviewer?: number
}
export interface Purchase extends Omit<Offer,'full_price_minor'> {
  id: number; state: 'checkout' | 'manual' | 'confirmed' | 'revoked'
}
export const membershipAreas = [
  { path: 'approvals', title: 'Approvals', resource: 'tm2MembershipApprovals' },
  { path: 'cycles', title: 'Cycles', resource: 'tm2MembershipCycles' },
  { path: 'fees', title: 'Membership fees', resource: 'tm2Catalogue' },
  { path: 'deposits', title: 'Deposits', resource: 'tm2ManualMembershipPayments' },
  { path: 'policy', title: 'Trip pricing', resource: 'tm2MembershipPolicy' },
]
export interface Period { starts_on: string; ends_on: string }
export interface Cycle extends Period { id: number }
export interface Offer extends Period {
  cycle_id: number; variant_id: number; product_name: string; variant_name: string
  amount_minor: number; full_price_minor: number; currency: string
}
export interface Deposit extends Period {
  id: number; cycle_id: number; member_name: string; product_name: string
  amount_minor: number; received_on: string | null
}
export function quote(offer: Offer | Purchase) {
  const { cycle_id, variant_id, starts_on, ends_on, currency, amount_minor } = offer
  return { cycle_id, variant_id, starts_on, ends_on, currency, amount_minor }
}
export function checkoutKind(minor: number) {
  return minor === 0 ? 'free' : minor < 50 ? 'manual' : 'card'
}
