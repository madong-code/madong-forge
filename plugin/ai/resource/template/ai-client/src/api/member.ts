/* eslint-disable @typescript-eslint/no-explicit-any */
import request from './request'

export interface MemberProfile {
  id: number | string
  username?: string
  nickname?: string
  avatar?: string
  phone?: string
  email?: string
  gender?: number
  birthday?: string
  bio?: string
  points?: number
  balance?: number
  level?: number
  level_name?: string
  permissions?: string[]
  created_at?: string | number
  updated_at?: string | number
  [key: string]: any
}

export interface AvatarUploadResult {
  url: string
  filename?: string
}

export const memberApi = {
  profile: () => request.get<MemberProfile>('/member/user-info'),
  update: (data: Partial<MemberProfile>) => request.put<boolean>('/member/user/update', data),
  uploadAvatar: (file: File) => {
    const formData = new FormData()
    formData.append('file', file)
    return request.upload<AvatarUploadResult>('/member/user/avatar', formData)
  },
  changePassword: (data: { old_password: string; new_password: string }) =>
    request.put<boolean>('/member/user/change-password', data),
}
