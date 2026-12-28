import Network from './network'
import Signaling, { SignalingError } from './signaling'
import Latency from './latency'
import { PeerConfiguration, SignalingPacketTypes } from './types'

const LatencyRestartIceThreshold = 1000 // ms
const ReconnectionWindow = 8000 // ms
const LatencyReportIntervals = [10, 25, 50, 75, 100] as const

export default class Peer {
  public readonly conn: RTCPeerConnection

  // Signaling state:
  private makingOffer: boolean = false
  private ignoreOffer: boolean = false
  private isSettingRemoteAnswerPending: boolean = false
  private readonly pendingRemoteCandidates: RTCIceCandidate[] = []

  // Connection state:
  private opened: boolean = false
  private closing: boolean = false
  private reconnecting: boolean = false
  private abortReconnectionAt: number = 0
  private allowNextManualRestartIceAt: number = 0

  public latency: Latency = new Latency(this)
  private lastMessageReceivedAt: number = 0

  private politenessTimeout?: ReturnType<typeof setTimeout>
  private readonly reportLatencyEventTimeouts: Array<ReturnType<typeof setTimeout>> = []
  private readonly checkStateInterval: ReturnType<typeof setInterval>
  private readonly channels: { [name: string]: RTCDataChannel }

  /**
   * @internal
   */
  constructor (private readonly network: Network, private readonly signaling: Signaling, public readonly id: string, public readonly config: PeerConfiguration, private readonly polite: boolean) {
    this.channels = {}
    this.network.log('creating peer')

    this.conn = new RTCPeerConnection(config)
    this.conn.addEventListener('icecandidate', e => {
      if (e.candidate == null || e.candidate.candidate === '') return
      void this.sendCandidate(e.candidate).catch(e => {
        this.network._onSignalingError(new SignalingError('unknown-error', String(e)))
      })
    })
    this.conn.addEventListener('negotiationneeded', () => {
      this.politenessTimeout = setTimeout(() => {
        void this.handleNegotiationNeeded()
      }, this.polite ? 100 : 0)
    })

    this.checkStateInterval = setInterval(() => {
      this.checkState()
    }, 500)
    this.conn.addEventListener('signalingstatechange', () => this.checkState())
    this.conn.addEventListener('connectionstatechange', () => this.checkState())
    this.conn.addEventListener('iceconnectionstatechange', () => this.checkState())

    this.network.emit('connecting', this)

    let i = 0
    for (const label in this.network.dataChannels) {
      const chan = this.conn.createDataChannel(label, {
        ...this.network.dataChannels[label],
        id: i++,
        negotiated: true
      })
      chan.binaryType = 'arraybuffer'
      chan.addEventListener('error', e => this.onError(e))
      chan.addEventListener('closing', () => this.checkState())
      chan.addEventListener('close', () => this.checkState())
      chan.addEventListener('open', () => {
        if (!this.opened && !Object.values(this.channels).some(c => c.readyState !== 'open')) {
          if ('control' in this.channels) {
            this.latency = new Latency(this, this.channels.control)
          }

          if (this.politenessTimeout !== undefined) {
            clearTimeout(this.politenessTimeout)
          }

          this.signaling.send({
            type: 'connected',
            id: this.id
          })
          this.opened = true
          this.network.emit('connected', this)
          void this.signaling.event('rtc', 'connected', { target: this.id })
          for (const seconds of LatencyReportIntervals) {
            this.reportLatencyEventTimeouts.push(setTimeout(() => {
              void this.signaling.event('rtc', `avg-latency-at-${seconds}s`, { target: this.id, latency: `${this.latency.average}` })
            }, seconds * 1000))
          }
        }
      })
      chan.addEventListener('message', e => {
        this.lastMessageReceivedAt = performance.now()
        if (label !== 'control') {
          this.network.emit('message', this, label, e.data)
        }
      })
      this.channels[label] = chan
    }
  }

  public close (reason?: string): void {
    if (this.closing) {
      return
    }
    this.closing = true

    // Inform signaling server that the peer has been disconnected:
    this.signaling.send({
      type: 'disconnected',
      id: this.id,
      reason: reason ?? 'normal closure'
    })

    Object.values(this.channels).forEach(c => c.close())
    this.conn.close()
    this.network._removePeer(this)
    if (this.checkStateInterval != null) {
      clearInterval(this.checkStateInterval)
    }
    for (const reportLatencyEventTimeout of this.reportLatencyEventTimeouts) {
      clearTimeout(reportLatencyEventTimeout)
    }
    this.reportLatencyEventTimeouts.length = 0

    if (this.opened) {
      this.network.emit('disconnected', this)
      void this.signaling.event('rtc', 'disconnected', {
        target: this.id,
        reason: reason ?? '',
        reconnecting: this.reconnecting ? 'true' : 'false'
      })
    }
  }

  private checkState (): void {
    const now = performance.now()
    const connectionState = this.conn.connectionState ?? this.conn.iceConnectionState
    if (this.closing) {
      return
    }
    if (!this.opened) {
      if (connectionState === 'failed') {
        this.close('connecting failed')
      }
      return
    }
    if (Object.values(this.channels).some(c => c.readyState !== 'open')) {
      this.close('data channel closed')
    }
    // console.log('state', this.id, this.conn.connectionState, this.conn.iceConnectionState, Object.values(this.channels).map(c => c.readyState))
    if (!this.reconnecting && (connectionState === 'disconnected' || connectionState === 'failed')) {
      this.reconnecting = true
      this.abortReconnectionAt = now + ReconnectionWindow
      this.network.emit('reconnecting', this)
      void this.signaling.event('rtc', 'attempt-reconnect', { target: this.id })
    } else if (this.reconnecting && connectionState === 'connected') {
      this.reconnecting = false
      this.network.emit('reconnected', this)
      void this.signaling.event('rtc', 'attempt-reconnected', { target: this.id })
    } else if (this.reconnecting && now > this.abortReconnectionAt) {
      this.close('reconnection timed out')
    }
    if (!this.reconnecting && 'control' in this.channels) {
      const lastPing = this.lastMessageReceivedAt
      if (lastPing !== 0) {
        const delta = now - lastPing
        if (delta > LatencyRestartIceThreshold && now > this.allowNextManualRestartIceAt) {
          this.allowNextManualRestartIceAt = now + 10000
          this.conn.restartIce()
        }
      }
    }
  }

  private async sendCandidate (candidate: RTCIceCandidate): Promise<void> {
    const proxy = this.config.testproxyURL
    if (proxy !== undefined) {
      // The Go proxy and the test peers share a host. Forward only IPv4 UDP
      // host ports and advertise only the proxy's loopback socket.
      if (candidate.protocol !== 'udp' || candidate.type !== 'host' || candidate.port == null ||
          candidate.address == null || !/^\d+\.\d+\.\d+\.\d+$/.test(candidate.address)) return
      const query = new URLSearchParams({ id: this.network.id + this.id, port: String(candidate.port) })
      const response = await fetch(proxy + '/create?' + query.toString())
      const port = Number(await response.text())
      if (!response.ok || !Number.isInteger(port) || port < 1 || port > 65535) throw new Error('Invalid test proxy port')
      const fields = candidate.candidate.split(' ')
      fields[4] = '127.0.0.1'
      fields[5] = String(port)
      candidate = new RTCIceCandidate({ ...candidate.toJSON(), candidate: fields.join(' ') })
    }
    if (!this.closing) {
      this.signaling.send({ type: 'candidate', source: this.network.id, recipient: this.id, candidate })
    }
  }

  private async sendLocalDescription (): Promise<void> {
    await this.conn.setLocalDescription()
    let description = this.conn.localDescription
    if (description == null || this.closing) return
    if (this.config.testproxyURL !== undefined) {
      // Trickle only proxied candidates, even when gathering finished early.
      const sdp = description.sdp.split('\r\n').filter(line => !line.startsWith('a=candidate:') && line !== 'a=end-of-candidates').join('\r\n')
      description = new RTCSessionDescription({ type: description.type, sdp })
    }
    this.signaling.send({ type: 'description', source: this.network.id, recipient: this.id, description })
  }

  private async handleNegotiationNeeded (): Promise<void> {
    try {
      if (this.closing) {
        return
      }
      this.makingOffer = true
      await this.sendLocalDescription()
    } catch (e) {
      const error = new SignalingError('unknown-error', e as string)
      this.network._onSignalingError(error)
    } finally {
      this.makingOffer = false
    }
  }

  private onError (e: Event): void {
    this.network.emit('rtcerror', e)
    if (this.network.listenerCount('rtcerror') === 0) {
      console.error('rtcerror not handled:', e)
    }
    this.checkState()
    void this.signaling.event('rtc', 'error', { target: this.id, error: JSON.stringify(e) })
  }

  private async addIceCandidate (candidate: RTCIceCandidate): Promise<void> {
    try {
      await this.conn.addIceCandidate(candidate)
    } catch (e) {
      if (!this.ignoreOffer) {
        throw e
      }
    }
  }

  private async drainPendingCandidates (): Promise<void> {
    const candidates = this.pendingRemoteCandidates.splice(0)
    for (const candidate of candidates) {
      await this.addIceCandidate(candidate)
    }
  }

  /**
   * @internal
   */
  async _onSignalingMessage (packet: SignalingPacketTypes): Promise<void> {
    switch (packet.type) {
      case 'candidate':
        if (packet.candidate != null) {
          if (this.conn.remoteDescription == null) {
            if (!this.ignoreOffer) {
              this.pendingRemoteCandidates.push(packet.candidate)
            }
            return
          }
          await this.addIceCandidate(packet.candidate)
        }
        break

      case 'description':
        {
          const { description } = packet
          const readyForOffer =
            !this.makingOffer &&
            (this.conn.signalingState === 'stable' || this.isSettingRemoteAnswerPending)
          const offerCollision = description.type === 'offer' && !readyForOffer

          this.ignoreOffer = !this.polite && offerCollision
          if (this.ignoreOffer) {
            return
          }
          if (description.type === 'answer' && this.conn.signalingState !== 'have-local-offer') {
            this.network.log('ignoring stale remote answer from', this.id, 'in state', this.conn.signalingState)
            return
          }
          this.isSettingRemoteAnswerPending = description.type === 'answer'
          try {
            await this.conn.setRemoteDescription(description)
          } finally {
            this.isSettingRemoteAnswerPending = false
          }
          await this.drainPendingCandidates()
          if (description.type === 'offer') {
            await this.sendLocalDescription()
          }
        }
        break
    }
  }

  send (channel: string, data: string | Blob | ArrayBuffer | ArrayBufferView): void {
    if (!(channel in this.channels)) {
      throw new Error('unknown channel ' + channel)
    }
    const chan = this.channels[channel]
    if (chan.readyState === 'open') {
      chan.send(data as any)
    }
  }

  get maxMessageSize (): number | null {
    return this.conn.sctp?.maxMessageSize ?? null
  }

  toString (): string {
    return `[Peer: ${this.id}]`
  }
}
