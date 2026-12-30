import type { Network } from '../../lib'

// Each player has its own page. Only install this hook in scenarios that
// need to interrupt WebRTC traffic, and keep direct ICE candidates off the wire.
export function interceptWebRTC (url: string, network: () => Network): () => void {
  let active = true

  window.RTCPeerConnection = class extends RTCPeerConnection {
    private description?: RTCSessionDescription

    constructor (config?: RTCConfiguration) {
      super(config)
      this.addEventListener('icecandidate', event => {
        if (active) {
          event.stopImmediatePropagation()
        }
      })
    }

    get localDescription (): RTCSessionDescription | null {
      return this.description ?? super.localDescription
    }

    async setLocalDescription (init?: RTCLocalSessionDescriptionInit): Promise<void> {
      this.description = undefined
      await super.setLocalDescription(init)
      if (!active) {
        return
      }

      await gatherCandidates(this)
      const local = super.localDescription
      if (local == null) {
        return
      }

      const net = network()
      const peer = Array.from(net.peers.values()).find(peer => peer.conn === this)
      if (peer == null) {
        throw new Error('Missing peer for proxy')
      }

      const lines = []
      for (const line of local.sdp.split('\r\n')) {
        if (!line.startsWith('a=candidate:')) {
          lines.push(line)
          continue
        }

        const fields = line.split(' ')
        const address = fields[4]
        if (fields[2].toLowerCase() !== 'udp' || fields[7] !== 'host' || !/^\d+\.\d+\.\d+\.\d+$/.test(address)) {
          continue
        }

        const params = new URLSearchParams({
          from: net.id,
          to: peer.id,
          address,
          port: fields[5]
        })
        const response = await fetch(`${url}/create?${params.toString()}`)
        if (!response.ok) {
          throw new Error(await response.text())
        }

        fields[4] = '127.0.0.1'
        fields[5] = await response.text()
        lines.push(fields.join(' '))
      }

      this.description = new RTCSessionDescription({
        type: local.type,
        sdp: lines.join('\r\n')
      })
    }
  }

  return () => {
    active = false
  }
}

async function gatherCandidates (conn: RTCPeerConnection): Promise<void> {
  if (conn.iceGatheringState === 'complete') {
    return
  }

  await new Promise<void>((resolve, reject) => {
    const timeout = window.setTimeout(() => {
      conn.removeEventListener('icegatheringstatechange', onChange)
      reject(new Error('ICE gathering timed out'))
    }, 5000)

    const onChange = (): void => {
      if (conn.iceGatheringState === 'complete') {
        conn.removeEventListener('icegatheringstatechange', onChange)
        window.clearTimeout(timeout)
        resolve()
      }
    }
    conn.addEventListener('icegatheringstatechange', onChange)
  })
}
