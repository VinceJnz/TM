export interface Offer {
  id: number
  product_id: number
  product_name: string
  variant_name: string
  price_minor: number
  currency: string
  charge_unit: string
  required_per_participant?: boolean
  description?: string
}

export interface Question {
  key: string
  label: string
  type: 'text' | 'yes_no' | 'single_choice' | 'multiple_choice'
  options?: string[]
  required: boolean
}
export interface EventForm {
  id: number
  questionnaire_revision_id: number
  starts_on: string
  ends_on: string
  questions: Question[]
}

export type Answers = Record<string, string | string[] | boolean | null>
export function collectAnswers(questions: Question[], answers: Answers) {
  const result: Answers = {}
  for (const q of questions) {
    const a = answers[q.key]
    if (a == null || (typeof a === 'string' && !a.trim()) || (Array.isArray(a) && !a.length)) {
      if (q.required) throw Error('Please answer “' + q.label + '”.')
      continue
    }
    result[q.key] = a
  }
  return result
}

export function selectChoices(offers: Offer[], selected: Record<number, number | null>) {
  const choices = []
  for (const product of new Set(offers.map(o => o.product_id))) {
    const match = offers.find(o => o.product_id === product && selected[product] === o.id)
    if (match) choices.push({ variant_id: match.id, price_minor: match.price_minor })
    else if (selected[product] || offers.some(o => o.product_id === product && o.required_per_participant)) {
      throw Error('Choose an available rate for each required product.')
    }
  }
  if (!choices.length) throw Error('Select a rate for each participant.')
  return choices
}

export function nextDate(day: string) {
  return new Date(Date.parse(day) + 86400000).toISOString().slice(0, 10)
}
