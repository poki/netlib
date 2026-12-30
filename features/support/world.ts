import { After, AfterAll, Before, BeforeAll, setWorldConstructor, World as CucumberWorld, setDefaultTimeout } from '@cucumber/cucumber'
import { spawn } from 'child_process'
import { unlinkSync } from 'fs'

import fetch from 'node-fetch'
import ws from 'ws'
import { RTCIceCandidate, RTCPeerConnection, RTCSessionDescription } from '@webrtc-node/webrtc'

import { Player } from './types'
import { PeerConfiguration } from '../../lib/types'

import { Network } from '../../lib'

;(global as any).fetch = fetch
;(global as any).WebSocket = ws
Object.assign(global, { RTCIceCandidate, RTCPeerConnection, RTCSessionDescription })

process.env.NODE_ENV = 'test'

interface backend {
  process: ReturnType<typeof spawn>
  port: number
  wait: Promise<void>
}

setDefaultTimeout(120 * 1000)

export class World extends CucumberWorld {
  public scenarioRunning: boolean = false

  public backends: Map<string, backend> = new Map<string, backend>()

  public signalingURL?: string
  public testproxyURL?: string
  public useTestProxy: boolean = false
  public databaseURL?: string

  public players: Map<string, Player> = new Map<string, Player>()
  public lastError: Map<string, Error> = new Map<string, Error>()

  public print (message: string): void {
    if (this.scenarioRunning) {
      void this.attach(message)
    } else {
      // void this.attach(message)
    }
  }

  public async createPlayer (playerName: string, gameID: string): Promise<Player> {
    return await new Promise((resolve) => {
      const config: PeerConfiguration = {}
      if (this.useTestProxy) {
        config.testproxyURL = this.testproxyURL
      }
      const network = new Network(gameID, config, this.signalingURL)
      const player = new Player(playerName, network)
      this.players.set(playerName, player)

      // Give the Network some time to connect to the signaling server.
      // Giving this some time makes our test less flaky.
      setTimeout(() => {
        resolve(player)
      }, 50)
    })
  }
}
setWorldConstructor(World)

BeforeAll(async () => await new Promise(resolve => {
  let c = 2;
  ['signaling', 'testproxy'].forEach(backend => {
    const proc = spawn('go', ['build', '-o', `/tmp/netlib-cucumber-${backend}`, `cmd/${backend}/main.go`], {
      windowsHide: true,
      stdio: 'inherit'
    })
    proc.on('close', () => {
      if (proc.exitCode !== 0) {
        console.log('failed to compile', backend)
        process.exit(1)
      }
      if (--c === 0) {
        resolve(undefined)
      }
    })
  })
}))

AfterAll(function () {
  unlinkSync('/tmp/netlib-cucumber-signaling')
  unlinkSync('/tmp/netlib-cucumber-testproxy')
})

Before(function (this: World) {
  this.scenarioRunning = true
})
After(function (this: World) {
  this.scenarioRunning = false
})
