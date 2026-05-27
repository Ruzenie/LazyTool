import { useState, useEffect } from 'react'

export interface RunningApp {
  BundleID: string
  Name: string
  PID: number
  IsFront: boolean
}

export interface Device {
  id: string
  name: string
  platform: string
  status: string
  last_seen: string
  apps?: RunningApp[]
}

export function useDevices() {
  const [devices, setDevices] = useState<Device[]>([])

  useEffect(() => {
    fetch('/api/devices').then(r => r.json()).then(setDevices).catch(() => {})

    const socket = new WebSocket(`ws://${location.host}/ws`)
    socket.onmessage = (e) => {
      try {
        const msg = JSON.parse(e.data)
        if (msg.type === 'device.update') {
          setDevices(prev => {
            const idx = prev.findIndex(d => d.id === msg.data.DeviceID)
            const updated: Device = {
              id: msg.data.DeviceID,
              name: msg.data.DeviceName,
              platform: msg.data.Platform,
              status: 'online',
              last_seen: msg.data.Timestamp,
              apps: msg.data.Apps,
            }
            if (idx >= 0) {
              const next = [...prev]
              next[idx] = updated
              return next
            }
            return [...prev, updated]
          })
        }
      } catch (err) {
        console.error('WebSocket message parse error:', err)
      }
    }
    socket.onerror = (err) => {
      console.error('WebSocket error:', err)
    }
    return () => socket.close()
  }, [])

  return devices
}
