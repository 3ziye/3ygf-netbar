import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { ResourceCenter } from './CoreMenus.jsx'

vi.mock('../api.js', () => ({
  listResources: vi.fn(),
  listPackages: vi.fn(),
  syncClients: vi.fn(),
}))
vi.mock('./GamesMenu.jsx', () => ({ default: () => <div data-testid="games-menu">GAMES_MENU</div> }))
vi.mock('./SpecialResources.jsx', () => ({ default: () => <div data-testid="special-resources">SPECIAL_RESOURCES</div> }))

import { listResources, listPackages, syncClients } from '../api.js'

describe('ResourceCenter', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listResources.mockResolvedValue([{ kind: 'game' }, { kind: 'app' }, { kind: 'patch' }])
    listPackages.mockResolvedValue([{ id: 'p1' }])
    syncClients.mockResolvedValue({ ok: true })
  })

  it('shows counts, switches tabs and syncs to stores', async () => {
    render(<ResourceCenter />)
    await waitFor(() => expect(screen.getByText(/2 个游戏\/软件 · 1 个更新包/)).toBeTruthy())
    expect(screen.getByTestId('games-menu')).toBeTruthy()

    fireEvent.click(screen.getByText('游戏资源上传与同步'))
    expect(screen.getByTestId('special-resources')).toBeTruthy()

    fireEvent.click(screen.getByText('同步到门店'))
    await waitFor(() => expect(screen.getByText(/同步指令已下发/)).toBeTruthy())
    expect(syncClients).toHaveBeenCalledOnce()
  })
})
