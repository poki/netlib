export const allEvents = [
  'close',
  'ready',
  'lobby',
  'left',
  'connected',
  'disconnected',
  'reconnecting',
  'reconnected',
  'message',
  'signalingerror',
  'signalingreconnected',
  'leader',
  'lobbyUpdated'
] as const

export interface RecordedEvent {
  eventName: string
  eventPayload: unknown[]
}

export class EventRecorder {
  private readonly events: RecordedEvent[] = []
  private scanIndex = 0
  private readonly listeners = new Set<() => void>()

  record (eventName: string, args: unknown[]): void {
    this.events.push({
      eventName,
      eventPayload: args.map(serializeArg)
    })
    this.listeners.forEach(notify => {
      notify()
    })
  }

  snapshot (): { events: RecordedEvent[], scanIndex: number } {
    return {
      events: this.events.slice(),
      scanIndex: this.scanIndex
    }
  }

  find (eventName: string, newOnly: boolean): RecordedEvent | undefined {
    const start = newOnly ? this.scanIndex : 0
    return this.events.find((event, i) => i >= start && event.eventName === eventName)
  }

  async waitFor (eventName: string, matchArguments: unknown[], consume: boolean): Promise<RecordedEvent> {
    if (!allEvents.some(name => name === eventName)) {
      throw new Error(`Event type ${eventName} not tracked, add to allEvents in features/fixtures/events.ts`)
    }

    const find = (): RecordedEvent | null => {
      const ix = this.events.slice(this.scanIndex).findIndex(event => matchEvent(event, eventName, matchArguments))
      if (ix >= 0) {
        const event = this.events[this.scanIndex + ix]
        if (consume) {
          this.scanIndex += ix + 1
        }
        return event
      }
      return null
    }

    const event = find()
    if (event != null) {
      return event
    }

    return await new Promise((resolve, reject) => {
      const notify = (): void => {
        const event = find()
        if (event != null) {
          this.listeners.delete(notify)
          clearTimeout(timeout)
          resolve(event)
        }
      }
      this.listeners.add(notify)

      const timeout = setTimeout(() => {
        const sameEvents = this.events.slice(this.scanIndex).filter(event => event.eventName === eventName)
        const others = sameEvents.map(event => event.eventPayload.map(arg => `${JSON.stringify(arg)}`).join(',')).join(' + ')
        this.listeners.delete(notify)
        reject(new Error(`Event not found, timed out, got: ${others}`))
      }, 20000)
    })
  }
}

function serializeArg (value: unknown): unknown {
  if (value == null) {
    return value
  }
  if (typeof value !== 'object') {
    return value
  }

  const proto = Object.getPrototypeOf(value)
  if (!Array.isArray(value) && proto !== Object.prototype && proto !== null && typeof value.toString === 'function') {
    return String(value)
  }

  try {
    return JSON.parse(JSON.stringify(value)) as unknown
  } catch (_) {
    return String(value)
  }
}

function normalizeComparable (value: unknown, topLevel = true): unknown {
  if (value == null || typeof value !== 'object') {
    return value
  }
  if (Array.isArray(value)) {
    return value.map(item => normalizeComparable(item, false))
  }

  const normalized: Record<string, unknown> = {}
  Object.keys(value).sort().forEach(key => {
    if (topLevel && (key === 'createdAt' || key === 'updatedAt')) {
      return
    }
    normalized[key] = normalizeComparable((value as Record<string, unknown>)[key], false)
  })
  return normalized
}

function valuesEqual (actual: unknown, expected: unknown): boolean {
  return JSON.stringify(normalizeComparable(actual)) === JSON.stringify(normalizeComparable(expected))
}

function matchEvent (event: RecordedEvent, eventName: string, matchArguments: unknown[]): boolean {
  if (event.eventName !== eventName) {
    return false
  }

  return matchArguments.every((arg, i) => {
    const actual = event.eventPayload[i]
    if (typeof arg === 'string') {
      return String(actual) === arg
    }
    if (actual != null && typeof actual === 'object') {
      return valuesEqual(actual, arg)
    }
    return actual === arg
  })
}
