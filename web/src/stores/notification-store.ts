/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { create } from 'zustand'
import { persist } from 'zustand/middleware'

const REMINDER_SESSION_KEY = 'notification-reminders'

function getSessionReminderKeys(): string[] {
  try {
    const value: unknown = JSON.parse(
      window.sessionStorage.getItem(REMINDER_SESSION_KEY) || '[]'
    )
    if (!Array.isArray(value)) return []
    return value.filter((key): key is string => typeof key === 'string')
  } catch {
    return []
  }
}

interface NotificationState {
  // Last read Notice content signature (full trimmed message)
  lastReadNotice: string
  // Array of read announcement keys (id or content hash)
  readAnnouncementKeys: string[]
  shownReminderKeys: string[]
  markReminderShown: (key: string) => void
  // Timestamp of last "Close Today" action
  closedUntilDate: string | null

  // Actions
  markNoticeRead: (noticeContent: string) => void
  markAnnouncementsRead: (keys: string[]) => void
  setClosedUntilDate: (date: string | null) => void
  isAnnouncementRead: (key: string) => boolean
  isNoticeClosed: () => boolean
}

/**
 * Notification store for tracking read status of Notice and Announcements
 * Persists to localStorage to maintain state across sessions
 */
export const useNotificationStore = create<NotificationState>()(
  persist(
    (set, get) => ({
      lastReadNotice: '',
      readAnnouncementKeys: [],
      shownReminderKeys: getSessionReminderKeys(),
      markReminderShown: (key) =>
        set((state) => {
          const keys = [...new Set([...state.shownReminderKeys, key])]
          try {
            window.sessionStorage.setItem(
              REMINDER_SESSION_KEY,
              JSON.stringify(keys)
            )
          } catch {
            // Keep the in-memory reminder state when session storage is unavailable.
          }
          return { shownReminderKeys: keys }
        }),
      closedUntilDate: null,

      markNoticeRead: (noticeContent: string) => {
        // Persist the full trimmed content so edits beyond 100 chars register
        const normalizedContent = noticeContent.trim()
        set({ lastReadNotice: normalizedContent })
      },

      markAnnouncementsRead: (keys: string[]) => {
        set((state) => ({
          readAnnouncementKeys: [
            ...new Set([...state.readAnnouncementKeys, ...keys]),
          ],
        }))
      },

      setClosedUntilDate: (date: string | null) => {
        set({ closedUntilDate: date })
      },

      isAnnouncementRead: (key: string) => {
        return get().readAnnouncementKeys.includes(key)
      },

      isNoticeClosed: () => {
        const { closedUntilDate } = get()
        if (!closedUntilDate) return false

        const today = new Date().toDateString()
        return closedUntilDate === today
      },
    }),
    {
      name: 'notification-storage',
      partialize: (state) => ({
        lastReadNotice: state.lastReadNotice,
        readAnnouncementKeys: state.readAnnouncementKeys,
        closedUntilDate: state.closedUntilDate,
      }),
      // Automatic reminders are session-scoped; read status remains persistent.
      merge: (persistedState, currentState) => ({
        ...currentState,
        ...(persistedState as Partial<NotificationState> | undefined),
        shownReminderKeys: currentState.shownReminderKeys,
      }),
    }
  )
)
