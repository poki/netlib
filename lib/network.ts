import { EventEmitter } from 'eventemitter3'

import { DefaultDataChannels, DefaultRTCConfiguration, DefaultSignalingURL } from '.'
import { LobbyListEntry, LobbySettings, PeerConfiguration, PlayerCounts, JoinOrCreateSettings } from './types'
import Signaling, { SignalingError } from './signaling'
import Peer from './peer'
import Credentials from './credentials'

interface NetworkListeners {
  ready: () => void | Promise<void>
  lobby: (code: string, lobbyInfo: LobbyListEntry) => void | Promise<void>
  left: () => void | Promise<void>
  leader: (leader: string) => void | Promise<void>
  lobbyUpdated: (code: string, settings: LobbySettings) => void | Promise<void>
  connecting: (peer: Peer) => void | Promise<void>
  connected: (peer: Peer) => void | Promise<void>
  reconnecting: (peer: Peer) => void | Promise<void>
  reconnected: (peer: Peer) => void | Promise<void>
  disconnected: (peer: Peer) => void | Promise<void>
  signalingreconnected: () => void | Promise<void>
  failed: () => void | Promise<void>
  message: (peer: Peer, channel: string, data: string | Blob | ArrayBuffer | ArrayBufferView) => void | Promise<void>
  close: (reason?: string) => void | Promise<void>
  rtcerror: (e: Event) => void | Promise<void> // TODO: Figure out how to make this e type be RTCErrorEvent
  signalingerror: (e: SignalingError) => void | Promise<void>
}

export default class Network extends EventEmitter<NetworkListeners> {
  private _closing: boolean = false
  public readonly peers: Map<string, Peer>
  private readonly signaling: Signaling
  private readonly credentials: Credentials
  public dataChannels: { [label: string]: RTCDataChannelInit } = DefaultDataChannels

  public log: (...data: any[]) => void = (...args: any[]) => {} // console.log

  private readonly unloadListener: () => void

  constructor (public readonly gameID: string, private readonly peerConfig: PeerConfiguration = DefaultRTCConfiguration, signalingURL: string = DefaultSignalingURL) {
    super()
    this.peers = new Map<string, Peer>()
    this.signaling = new Signaling(this, this.peers, signalingURL)
    this.credentials = new Credentials(this.signaling)

    this.unloadListener = () => this.close()
    if (typeof window !== 'undefined') {
      window.addEventListener('unload', this.unloadListener)
    }
  }

  async list (filter?: object, sort?: object, limit?: number): Promise<LobbyListEntry[]> {
    if (this._closing || this.signaling.receivedID === undefined) {
      return []
    }
    const filterString = (filter != null) ? JSON.stringify(filter) : undefined
    const sortString = (sort != null) ? JSON.stringify(sort) : undefined
    const reply = await this.signaling.request({
      type: 'list',
      filter: filterString,
      sort: sortString,
      limit
    })
    if (reply.type === 'lobbies') {
      return reply.lobbies
    }
    return []
  }

  async getPlayerCounts (filter?: object): Promise<PlayerCounts> {
    if (this._closing || this.signaling.receivedID === undefined) {
      throw new Error('network is closing or not connected')
    }
    const reply = await this.signaling.request({
      type: 'getPlayerCounts',
      filter: (filter != null) ? JSON.stringify(filter) : undefined
    })
    if (reply.type === 'playerCounts') {
      return reply.counts
    }
    throw new Error('unexpected player counts response')
  }

  async create (settings?: LobbySettings): Promise<string> {
    if (this._closing || this.signaling.receivedID === undefined) {
      return ''
    }
    const reply = await this.signaling.request({
      type: 'create',
      ...settings
    })
    if (reply.type === 'joined') {
      return reply.lobbyInfo.code
    }
    return ''
  }

  async join (lobby: string, password?: string): Promise<LobbyListEntry | undefined> {
    if (this._closing || this.signaling.receivedID === undefined) {
      return undefined
    }
    const reply = await this.signaling.request({
      type: 'join',
      lobby,
      password
    })
    if (reply.type === 'joined') {
      return reply.lobbyInfo
    }
    return undefined
  }

  async joinOrCreate (settings?: JoinOrCreateSettings): Promise<LobbyListEntry | undefined> {
    if (this._closing || this.signaling.receivedID === undefined) {
      return undefined
    }
    const reply = await this.signaling.request({
      type: 'joinOrCreate',
      ...settings,
      filter: settings?.filter != null ? JSON.stringify(settings.filter) : undefined
    })
    if (reply.type === 'joined') {
      return reply.lobbyInfo
    }
    return undefined
  }

  async setLobbySettings (settings: LobbySettings): Promise<true | Error> {
    if (this._closing || this.signaling.receivedID === undefined) {
      return new Error('network is closing or not connected')
    }
    await this.signaling.request({
      type: 'lobbyUpdate',
      ...settings
    })
    return true
  }

  async leave (): Promise<void> {
    if (this._closing || this.signaling.receivedID === undefined || this.signaling.currentLobby === undefined) {
      return
    }
    await this.signaling.request({ type: 'leave' })
    this.peers.forEach(peer => peer.close('left lobby'))
  }

  close (reason?: string): void {
    if (this._closing || this.signaling.receivedID === undefined) {
      return
    }
    this._closing = true
    this.emit('close', reason)

    if (this.id !== '') {
      this.signaling.send({
        type: 'close',
        id: this.id,
        reason: reason ?? 'normal closure'
      })
    }

    this.peers.forEach(peer => peer.close(reason))
    this.signaling.close()

    if (typeof window !== 'undefined') {
      window.removeEventListener('unload', this.unloadListener)
    }
  }

  send (channel: string, peerID: string, data: string | Blob | ArrayBuffer | ArrayBufferView): void {
    if (!(channel in this.dataChannels)) {
      throw new Error('unknown channel ' + channel)
    }
    if (this.peers.has(peerID)) {
      this.peers.get(peerID)?.send(channel, data)
    }
  }

  broadcast (channel: string, data: string | Blob | ArrayBuffer | ArrayBufferView): void {
    if (!(channel in this.dataChannels)) {
      throw new Error('unknown channel ' + channel)
    }
    this.peers.forEach(peer => peer.send(channel, data))
  }

  /**
   * @internal
   */
  async _addPeer (id: string, polite: boolean): Promise<void> {
    if (this._closing || this.peers.has(id)) {
      return
    }

    const config = await this.credentials.fillCredentials(this.peerConfig)

    if (this._closing || this.peers.has(id)) {
      return
    }

    config.iceServers = config.iceServers?.filter(server => !(server.urls.includes('turn:') && server.username === undefined))

    const peer = new Peer(this, this.signaling, id, config, polite)
    this.peers.set(id, peer)
  }

  /**
   * @internal
   */
  _removePeer (peer: Peer): boolean {
    return this.peers.delete(peer.id)
  }

  /**
   * @internal
   */
  _prefetchTURNCredentials (): void {
    this.credentials.fillCredentials(this.peerConfig).catch(() => {})
  }

  /**
   * @internal
   */
  _onSignalingError (e: SignalingError): void {
    this.emit('signalingerror', e)
    if (this.listenerCount('signalingerror') === 0) {
      console.error('signallingerror not handled:', e)
    }
    void this.signaling.event('signaling', 'error', { error: JSON.stringify(e) })
  }

  /**
   * @internal
   */
  _forceReconnectSignaling (): void {
    this.signaling.close()
  }

  get id (): string {
    return this.signaling.receivedID ?? ''
  }

  get closing (): boolean {
    return this._closing
  }

  get size (): number {
    return this.peers.size
  }

  get currentLobby (): string | undefined {
    return this.signaling.currentLobby
  }

  get currentLobbyInfo (): LobbyListEntry | undefined {
    return this.signaling.currentLobbyInfo
  }

  get currentLeader (): string | null | undefined {
    return this.signaling.currentLeader
  }
}
