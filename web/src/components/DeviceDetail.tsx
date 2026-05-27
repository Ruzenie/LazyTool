import type { Device } from '../hooks/useDevices'

const platformIcon: Record<string, string> = {
  macos: '💻', linux: '🖥', android: '📱', ios: '📱',
}

export function DeviceDetail({ device }: { device: Device }) {
  const icon = platformIcon[device.platform] || '💻'
  return (
    <div>
      <div className="flex items-center gap-4 mb-6">
        <span className="text-5xl">{icon}</span>
        <div>
          <h2 className="text-xl font-bold">{device.name || device.id}</h2>
          <p className="text-sm text-gray-500">{device.platform} · {device.status}</p>
        </div>
      </div>
      <h3 className="text-sm font-medium text-gray-400 mb-3">
        Running Apps ({device.apps?.length || 0})
      </h3>
      <div className="grid grid-cols-2 gap-2">
        {device.apps?.map(app => (
          <div
            key={app.PID}
            className={`p-3 rounded-lg border ${
              app.IsFront ? 'bg-green-950/30 border-green-800' : 'bg-gray-900 border-gray-800'
            }`}
          >
            <div className="font-medium text-sm">{app.Name}</div>
            <div className="text-xs text-gray-500">
              {app.IsFront ? '前台' : '后台'} · PID {app.PID}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
