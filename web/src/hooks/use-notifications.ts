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
import { queryOptions, useQuery } from '@tanstack/react-query'
import { useState } from 'react'

import { getNotice } from '@/lib/api'
import { noticeFeed, unreadPublication } from '@/lib/platform-news'
import { activePublications } from '@/lib/publications'
import { requireServerSuccess } from '@/lib/server-error-message'
import { statusQueryOptions } from '@/lib/status-query'
import { useNotificationStore } from '@/stores/notification-store'

export const noticeQueryOptions = queryOptions({
  queryKey: ['notice'],
  queryFn: async () => requireServerSuccess(await getNotice()),
  select: (response) =>
    typeof response?.data === 'string' ? response.data.trim() : '',
  staleTime: 60000,
})

/**
 * Hook to manage notifications (Notice + Announcements)
 * Provides unread counts and read status management
 */
export function useNotifications() {
  const [popoverOpen, setPopoverOpen] = useState(false)
  // Fetch Notice from API
  const {
    data: noticeContent = '',
    isLoading: noticeLoading,
    isError: noticeError,
  } = useQuery({
    ...noticeQueryOptions,
    refetchInterval: 60000,
  })

  // Fetch Announcements from status
  const {
    data: status,
    isLoading: statusLoading,
    isError: statusError,
  } = useQuery({
    ...statusQueryOptions,
    refetchInterval: 60000,
    notifyOnChangeProps: ['data', 'dataUpdatedAt', 'isLoading', 'isError'],
  })
  const announcements = activePublications(status)

  // Notification store
  const { lastReadNotice, readAnnouncementKeys } = useNotificationStore()

  const feed = noticeFeed(announcements, noticeContent)
  const unreadCount = feed.filter((item) =>
    unreadPublication(item, readAnnouncementKeys, lastReadNotice)
  ).length
  return {
    notice: noticeContent,
    announcements,
    unreadCount,
    popoverOpen,
    setPopoverOpen,
    loading: noticeLoading || statusLoading,
    failed: noticeError || statusError,
  }
}
