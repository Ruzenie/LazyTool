import { useState } from 'react'
import { useDevices } from './hooks/useDevices'
import { DeviceCard } from './components/DeviceCard'
import { DeviceDetail } from './components/DeviceDetail'

function App() {
  const devices = useDevices()
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const selected = devices.find(d => d.id === selectedId)

  return (
    <div className="h-screen flex flex-col bg-gray-950 text-gray-100">
      <header className="h-12 border-b border-gray-800 flex items-center px-4 justify-between">
        <span className="font-bold">偷懒工具</span>
        <span className="text-sm text-gray-500">{devices.length} devices</span>
      </header>
      <div className="flex flex-1 overflow-hidden">
        <aside className="w-56 border-r border-gray-800 p-3 overflow-y-auto">
          <p className="text-xs text-gray-500 uppercase mb-2">Devices</p>
          {devices.map(d => (
            <DeviceCard key={d.id} device={d} selected={d.id === selectedId} onClick={() => setSelectedId(d.id)} />
          ))}
        </aside>
        <main className="flex-1 p-6 overflow-y-auto">
          {selected ? <DeviceDetail device={selected} /> : <p className="text-gray-500">Select a device</p>}
        </main>
        <aside className="w-72 border-l border-gray-800 p-3 overflow-y-auto">
          <p className="text-xs text-gray-500 uppercase mb-2">Discussion Room</p>
          <p className="text-gray-400 text-sm">No active discussion</p>
        </aside>
      </div>
    </div>
  )
}

export default App
