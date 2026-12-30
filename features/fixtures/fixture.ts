import { interceptWebRTC } from './proxy'
import { Network } from '../../lib'
import { SignalingError } from '../../lib/signaling'
import type { JoinOrCreateSettings, PlayerCounts, LobbyListEntry, LobbySettings, PeerConfiguration } from '../../lib/types'
import { allEvents, EventRecorder, type RecordedEvent } from './events'

export default class Fixture {
  private stopProxy?: () => void
  private resumeReconnect?: () => void
  private network: Network | null = null
  private readonly events = new EventRecorder()

  async boot (gameID: string, testproxyURL: string): Promise<void> {
    const config: PeerConfiguration = {}
    if (testproxyURL !== '') {
      this.stopProxy = interceptWebRTC(testproxyURL, () => this.requireNetwork())
      config.iceCandidatePoolSize = 1
    }

    this.network = new Network(gameID, config, `ws://${location.host}/v0/signaling`)
    allEvents.forEach(eventName => {
      this.requireNetwork().on(eventName, (...args: unknown[]) => {
        this.events.record(eventName, args)
      })
    })
    this.requireNetwork().on('rtcerror', () => {})

    await this.events.waitFor('ready', [], false)
  }

  async createLobby (settings?: LobbySettings): Promise<string> {
    return await this.requireNetwork().create(settings ?? undefined)
  }

  async joinOrCreate (settings: JoinOrCreateSettings): Promise<void> {
    const network = this.requireNetwork()
    const lobby = await network.joinOrCreate(settings)
    if (lobby == null || lobby.code !== network.currentLobby) {
      throw new Error('join-or-create did not return the current lobby')
    }
  }

  async getPlayerCounts (filter?: object): Promise<PlayerCounts> {
    return await this.requireNetwork().getPlayerCounts(filter ?? undefined)
  }

  async joinLobby (code: string, password?: string): Promise<string> {
    const lobby = await this.requireNetwork().join(code, password ?? undefined)
    return lobby == null ? '' : lobby.code
  }

  async tryJoinLobby (code: string, password?: string): Promise<string> {
    try {
      await this.joinLobby(code, password)
      return ''
    } catch (error) {
      return normalizeError(error)
    }
  }

  broadcast (channel: string, message: string): void {
    this.requireNetwork().broadcast(channel, message)
  }

  async closeNetwork (waitForClose = false): Promise<void> {
    const socket = this.signalingSocket()
    this.requireNetwork().close()

    // The local close event fires before the server processes the close packet.
    if (waitForClose && socket.readyState !== WebSocket.CLOSED) {
      await new Promise<void>(resolve => {
        socket.addEventListener('close', () => {
          resolve()
        }, { once: true })
      })
    }
  }

  async leaveLobby (): Promise<void> {
    await this.requireNetwork().leave()
  }

  async listLobbies (filter?: object, sort?: object, limit?: number | null): Promise<LobbyListEntry[]> {
    const normalizedLimit = limit == null || limit === 0 ? undefined : limit
    return await this.requireNetwork().list(filter ?? undefined, sort ?? undefined, normalizedLimit)
  }

  async waitForEvent (eventName: string, matchArguments?: unknown[], consume?: boolean): Promise<RecordedEvent> {
    return await this.events.waitFor(eventName, matchArguments ?? [], consume !== false)
  }

  findEvent (eventName: string, newOnly: boolean): RecordedEvent | null {
    return this.events.find(eventName, newOnly) ?? null
  }

  networkID (): string {
    return this.requireNetwork().id
  }

  currentLobby (): string {
    return this.requireNetwork().currentLobby ?? ''
  }

  currentLeader (): string {
    return this.requireNetwork().currentLeader ?? ''
  }

  peerCount (): number {
    return this.requireNetwork().size
  }

  private signalingSocket (): WebSocket {
    const { signaling } = this.requireNetwork() as unknown as {
      signaling: { ws: WebSocket }
    }
    return signaling.ws
  }

  closeSignaling (): void {
    this.signalingSocket().close()
  }

  // Closes the websocket and holds back the automatic reconnect, which otherwise
  // happens after 100ms and can beat the server's leader election.
  pauseSignaling (): void {
    const { signaling } = this.requireNetwork() as unknown as {
      signaling: { reconnect: () => void }
    }
    const reconnect = signaling.reconnect
    let pending = false
    signaling.reconnect = () => { pending = true }

    this.resumeReconnect = () => {
      signaling.reconnect = reconnect
      // Without a held back attempt the websocket's own close timer still reconnects.
      if (pending) {
        signaling.reconnect()
      }
    }
    this.closeSignaling()
  }

  resumeSignaling (): void {
    if (this.resumeReconnect == null) {
      throw new Error('signaling is not paused')
    }
    this.resumeReconnect()
    this.resumeReconnect = undefined
  }

  forceReconnectSignaling (): void {
    this.requireNetwork()._forceReconnectSignaling()
  }

  clearTestProxy (): void {
    this.stopProxy?.()
  }

  uninterruptWhenConnectionState (peerID: string, stateName: string, url: string): void {
    const peer = this.requireNetwork().peers.get(peerID)
    if (peer == null) {
      throw new Error('Missing peer ' + peerID)
    }

    const onChange = (): void => {
      if (peer.conn.connectionState === stateName) {
        peer.conn.removeEventListener('connectionstatechange', onChange)
        fetch(url).catch(console.error)
      }
    }
    peer.conn.addEventListener('connectionstatechange', onChange)
  }

  async updateLobby (settings: LobbySettings): Promise<void> {
    const result = await this.requireNetwork().setLobbySettings(settings)
    if (result !== true) {
      throw result
    }
  }

  async tryUpdateLobby (settings: LobbySettings): Promise<string> {
    try {
      await this.updateLobby(settings)
      return ''
    } catch (error) {
      if (error instanceof SignalingError && error.type === 'server-error') {
        return error.message
      }
      throw error
    }
  }

  snapshot (): Record<string, unknown> {
    const peers = Array.from(this.requireNetwork().peers.values()).map(peer => {
      const { opened, closing, reconnecting } = peer as unknown as {
        opened: boolean
        closing: boolean
        reconnecting: boolean
      }

      const localDescription = peer.conn.localDescription
      const remoteDescription = peer.conn.remoteDescription
      const localCandidates = localDescription == null ? [] : localDescription.sdp.split('\r\n').filter(line => line.startsWith('a=candidate'))
      const remoteCandidates = remoteDescription == null ? [] : remoteDescription.sdp.split('\r\n').filter(line => line.startsWith('a=candidate'))

      return {
        id: peer.id,
        opened,
        closing,
        reconnecting,
        connectionState: peer.conn.connectionState,
        iceConnectionState: peer.conn.iceConnectionState,
        iceGatheringState: peer.conn.iceGatheringState,
        signalingState: peer.conn.signalingState,
        localDescription: localDescription == null ? '' : localDescription.type,
        remoteDescription: remoteDescription == null ? '' : remoteDescription.type,
        localCandidateCount: localCandidates.length,
        remoteCandidateCount: remoteCandidates.length
      }
    })

    return {
      networkID: this.networkID(),
      currentLobby: this.currentLobby(),
      currentLeader: this.currentLeader(),
      peerCount: this.peerCount(),
      peers,
      ...this.events.snapshot()
    }
  }

  private requireNetwork (): Network {
    if (this.network == null) {
      throw new Error('network is not booted')
    }
    return this.network
  }
}

function normalizeError (value: unknown): string {
  if (value == null) {
    return ''
  }
  if (typeof value === 'string') {
    return value
  }
  if (typeof value === 'object' && 'message' in value) {
    const message = value.message
    if (message != null) {
      return String(message)
    }
  }

  try {
    const encoded = JSON.stringify(value)
    return encoded == null ? String(value) : encoded
  } catch (_) {
    return String(value)
  }
}
