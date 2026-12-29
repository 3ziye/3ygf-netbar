import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import OpsMonitor from './OpsMonitor.jsx'

vi.mock('../api.js', () => ({
  opsStatus: vi.fn(),
  opsAlerts: vi.fn(),
}))

import { opsStatus, opsAlerts } from '../api.js'

describe('OpsMonitor', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    opsStatus.mockResolvedValue({
      online_n: 1,
      total_n: 2,
      servers: [
        { server_id: 'store-01', name: '一店', version: '0.5.0', health_status: 'online', health: { disk_free_gb: 40, components: [{ name: 'portal', status: 'up' }] }, license: { status: 'ok', seats: 50, valid_until: '2027-01-01' } },
        { server_id: 'store-02', name: '二店', version: '0.5.0', health_status: 'offline' },
      ],
    })
    opsAlerts.mockResolvedValue([
      { level: 'critical', kind: 'heartbeat', server_id: 'store-02', message: '心跳超时', at: '2026-12-29T10:00:00Z' },
    ])
  })

  it('renders health summary, server statuses and alerts', async () => {
    render(<OpsMonitor />)
    await waitFor(() => expect(screen.getByText(/在线 1 \/ 共 2/)).toBeTruthy())
    expect(screen.getByText('store-01')).toBeTruthy()
    expect(screen.getAllByText('store-02')).toHaveLength(2)
    expect(screen.getByText('在线')).toBeTruthy()
    expect(screen.getByText('离线')).toBeTruthy()
    expect(screen.getByText('心跳超时')).toBeTruthy()
    expect(screen.getByText('严重')).toBeTruthy()
  })
})
