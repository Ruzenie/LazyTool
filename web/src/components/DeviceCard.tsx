import type { Device } from '../hooks/useDevices'

const platformIcon: Record<string, string> = {
  macos: '💻', linux: '🖥', android: '📱', ios: '📱',
}

export function DeviceCard({ device, selected, onClick }: {
  device: Device
  selected: boolean
  onClick: () => void
}) {
  const icon = platformIcon[device.platform] || '💻'
  const frontApp = device.apps?.find(a => a.IsFront)
  const appCount = device.apps?.length || 0

  return (
    <button
      onClick={onClick}
      className={`w-full text-left p-3 rounded-lg mb-2 transition ${
        selected ? 'bg-blue-900/40 border border-blue-700' : 'bg-gray-900 border border-gray-800 hover:border-gray-700'
      }`}
    >
      <div className="flex items-center gap-2">
        <span className="text-lg">{icon}</span>
        <div className="flex-1 min-w-0">
          <div className="font-medium text-sm truncate">{device.name || device.id}</div>
          <div className="text-xs text-gray-500">{device.platform}</div>
        </div>
        <span aria-label={device.status} className={`w-2 h-2 rounded-full ${device.status === 'online' ? 'bg-green-400' : 'bg-gray-600'}`} />
      </div>
      {frontApp && (
        <div className="mt-2 text-xs text-gray-400">
          <span className="text-green-400">▶</span> {frontApp.Name} · {appCount} apps
        </div>
      )}
    </button>
  )
}
