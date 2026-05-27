import { useState } from 'react'

function App() {
  const [selectedDevice, setSelectedDevice] = useState<string | null>(null)

  return (
    <div className="h-screen flex flex-col bg-gray-950 text-gray-100">
      <header className="h-12 border-b border-gray-800 flex items-center px-4 justify-between">
        <span className="font-bold">偷懒工具</span>
        <span className="text-sm text-gray-500">Dashboard</span>
      </header>
      <div className="flex flex-1 overflow-hidden">
        <aside className="w-56 border-r border-gray-800 p-3 overflow-y-auto">
          <p className="text-xs text-gray-500 uppercase mb-2">Devices</p>
          <p className="text-gray-400 text-sm">Loading...</p>
        </aside>
        <main className="flex-1 p-4 overflow-y-auto">
          {selectedDevice
            ? <p className="text-gray-400">Device: {selectedDevice}</p>
            : <p className="text-gray-400">Select a device</p>
          }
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
