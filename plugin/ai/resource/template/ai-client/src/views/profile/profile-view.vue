<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import {
  Camera,
  IdCard,
  KeyRound,
  Loader2,
  Save,
  ShieldCheck,
  UserRound,
} from 'lucide-vue-next'
import { memberApi } from '../../api/member'
import type { MemberProfile } from '../../api/member'
import SettingsShell from '../../components/settings-shell.vue'
import ThirdPartyBindings from '../../components/auth/third-party-bindings.vue'
import { resolveAssetUrl } from '../../config'
import { fetchProfile, session, setSessionUser } from '../../stores/session'
import { t } from '../../composables/use-i18n'

defineOptions({ name: 'AiProfile' })

const loading = ref(false)
const saving = ref(false)
const avatarUploading = ref(false)
const avatarInputRef = ref<HTMLInputElement | null>(null)

const form = reactive({
  nickname: '',
  gender: 0,
  birthday: '',
  bio: '',
})

const passwordForm = reactive({
  old_password: '',
  new_password: '',
  confirm_password: '',
})
const passwordSaving = ref(false)

const user = computed<MemberProfile>(() => session.user || ({} as MemberProfile))
const avatarUrl = computed(() => resolveAssetUrl(String(session.user?.avatar || '')))
const userInitial = computed(() => String(user.value.nickname || user.value.username || '灵').slice(0, 1))
const levelLabel = computed(() => {
  const level: any = user.value.level
  if (level && typeof level === 'object') {
    return String(level.name || (level.level ? `Lv.${level.level}` : t('setting.normal_member')))
  }
  if (user.value.level_name) return String(user.value.level_name)
  return level ? `Lv.${level}` : t('setting.normal_member')
})

function normalizeBirthday(value: unknown): string {
  if (!value) return ''
  if (typeof value === 'number') {
    const date = new Date(value < 1e12 ? value * 1000 : value)
    if (Number.isNaN(date.getTime())) return ''
    return date.toISOString().slice(0, 10)
  }
  const text = String(value)
  const match = text.match(/^\d{4}-\d{2}-\d{2}/)
  return match ? match[0] : ''
}

function fillForm() {
  const data = session.user
  if (!data) return
  form.nickname = String(data.nickname || '')
  form.gender = Number(data.gender || 0)
  form.birthday = normalizeBirthday(data.birthday)
  form.bio = String(data.bio || '')
}

async function load() {
  loading.value = true
  try {
    await fetchProfile(true)
    fillForm()
  } catch (error: any) {
    ElMessage.error(error?.message || t('setting.profile_load_failed'))
  } finally {
    loading.value = false
  }
}

function pickAvatar() {
  avatarInputRef.value?.click()
}

async function onAvatarChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (!['image/jpeg', 'image/png', 'image/gif', 'image/webp'].includes(file.type)) {
    ElMessage.error(t('setting.avatar_type_invalid'))
    return
  }
  if (file.size > 2 * 1024 * 1024) {
    ElMessage.error(t('setting.avatar_too_large'))
    return
  }
  avatarUploading.value = true
  try {
    const res = await memberApi.uploadAvatar(file)
    if (res?.url) {
      setSessionUser({ avatar: res.url })
      ElMessage.success(t('setting.avatar_updated'))
    }
  } catch (error: any) {
    ElMessage.error(error?.message || t('setting.avatar_upload_failed'))
  } finally {
    avatarUploading.value = false
  }
}

async function saveProfile() {
  if (saving.value) return
  saving.value = true
  try {
    await memberApi.update({
      nickname: form.nickname.trim(),
      gender: Number(form.gender) || 0,
      birthday: form.birthday || '',
      bio: form.bio,
    })
    await fetchProfile(true)
    fillForm()
    ElMessage.success(t('setting.profile_saved'))
  } catch (error: any) {
    ElMessage.error(error?.message || t('common.failed'))
  } finally {
    saving.value = false
  }
}

async function savePassword() {
  if (passwordSaving.value) return
  if (!passwordForm.old_password) {
    ElMessage.warning(t('setting.need_old_password'))
    return
  }
  if (passwordForm.new_password.length < 6 || passwordForm.new_password.length > 32) {
    ElMessage.warning(t('setting.password_length'))
    return
  }
  if (passwordForm.new_password !== passwordForm.confirm_password) {
    ElMessage.warning(t('setting.password_mismatch'))
    return
  }
  if (passwordForm.new_password === passwordForm.old_password) {
    ElMessage.warning(t('setting.password_same'))
    return
  }
  passwordSaving.value = true
  try {
    await memberApi.changePassword({
      old_password: passwordForm.old_password,
      new_password: passwordForm.new_password,
    })
    passwordForm.old_password = ''
    passwordForm.new_password = ''
    passwordForm.confirm_password = ''
    ElMessage.success(t('setting.password_changed'))
  } catch (error: any) {
    ElMessage.error(error?.message || t('setting.password_change_failed'))
  } finally {
    passwordSaving.value = false
  }
}

onMounted(() => {
  void load()
})
</script>

<template>
  <SettingsShell :title="t('setting.profile')" :subtitle="t('setting.profile_desc')">
    <section class="lk-card">
      <div class="lk-card-head">
        <span class="lk-card-icon"><UserRound :size="17" /></span>
        <div>
          <h2>{{ t('setting.profile_basic') }}</h2>
          <p>{{ t('setting.profile_basic_desc') }}</p>
        </div>
        <span v-if="loading" class="lk-card-loading"><Loader2 :size="14" class="lk-spin" />{{ t('common.loading') }}</span>
      </div>

      <div class="lk-profile-top">
        <button type="button" class="lk-avatar-picker" :disabled="avatarUploading" :title="t('setting.change_avatar')" @click="pickAvatar">
          <img v-if="avatarUrl" :src="avatarUrl" :alt="t('setting.change_avatar')" >
          <span v-else class="lk-avatar-fallback">{{ userInitial }}</span>
          <span class="lk-avatar-mask">
            <Loader2 v-if="avatarUploading" :size="18" class="lk-spin" />
            <Camera v-else :size="18" />
            <em>{{ avatarUploading ? t('setting.avatar_uploading') : t('setting.change_avatar') }}</em>
          </span>
        </button>
        <input
          ref="avatarInputRef"
          type="file"
          accept="image/jpeg,image/png,image/gif,image/webp"
          class="lk-hidden-input"
          @change="onAvatarChange"
        >
        <div class="lk-profile-top-info">
          <strong>{{ form.nickname || user.username || t('setting.default_user') }}</strong>
          <span>@{{ user.username || 'member' }}</span>
          <em>{{ t('setting.avatar_hint') }}</em>
        </div>
      </div>

      <div class="lk-form-grid">
        <label class="lk-field">
          <span>{{ t('setting.nickname') }}</span>
          <input v-model="form.nickname" class="lk-settings-input" type="text" maxlength="32" :placeholder="t('setting.nickname_placeholder')">
        </label>
        <label class="lk-field">
          <span>{{ t('setting.gender') }}</span>
          <select v-model.number="form.gender" class="lk-settings-select">
            <option :value="0">{{ t('setting.gender_none') }}</option>
            <option :value="1">{{ t('setting.gender_male') }}</option>
            <option :value="2">{{ t('setting.gender_female') }}</option>
          </select>
        </label>
        <label class="lk-field">
          <span>{{ t('setting.birthday') }}</span>
          <input v-model="form.birthday" class="lk-settings-input" type="date">
        </label>
        <label class="lk-field lk-field-full">
          <span>{{ t('setting.bio') }}</span>
          <textarea v-model="form.bio" class="lk-settings-textarea" maxlength="200" :placeholder="t('setting.bio_placeholder')" />
        </label>
      </div>

      <div class="lk-card-actions">
        <button type="button" class="lk-primary-btn" :disabled="saving" @click="saveProfile">
          <Loader2 v-if="saving" :size="15" class="lk-spin" />
          <Save v-else :size="15" />
          <span>{{ saving ? t('setting.saving') : t('setting.save_profile') }}</span>
        </button>
      </div>
    </section>

    <section class="lk-card">
      <div class="lk-card-head">
        <span class="lk-card-icon blue"><IdCard :size="17" /></span>
        <div>
          <h2>{{ t('setting.account_info') }}</h2>
          <p>{{ t('setting.account_info_desc') }}</p>
        </div>
      </div>
      <div class="lk-info-grid">
        <div class="lk-info-item">
          <span>{{ t('setting.username') }}</span>
          <strong>{{ user.username || '—' }}</strong>
        </div>
        <div class="lk-info-item">
          <span>{{ t('setting.phone_number') }}</span>
          <strong>{{ user.phone || t('setting.unbound') }}</strong>
        </div>
        <div class="lk-info-item">
          <span>{{ t('setting.email') }}</span>
          <strong>{{ user.email || t('setting.unbound') }}</strong>
        </div>
        <div class="lk-info-item">
          <span>{{ t('setting.member_level') }}</span>
          <strong>{{ levelLabel }}</strong>
        </div>
        <div class="lk-info-item">
          <span>{{ t('setting.points') }}</span>
          <strong>{{ user.points ?? 0 }}</strong>
        </div>
        <div class="lk-info-item">
          <span>{{ t('setting.balance') }}</span>
          <strong>{{ user.balance ?? 0 }}</strong>
        </div>
      </div>
    </section>

    <ThirdPartyBindings />

    <section class="lk-card">
      <div class="lk-card-head">
        <span class="lk-card-icon amber"><KeyRound :size="17" /></span>
        <div>
          <h2>{{ t('setting.change_password') }}</h2>
          <p>{{ t('setting.change_password_desc') }}</p>
        </div>
      </div>
      <div class="lk-form-grid">
        <label class="lk-field lk-field-full">
          <span>{{ t('setting.old_password') }}</span>
          <input
            v-model="passwordForm.old_password"
            class="lk-settings-input"
            type="password"
            autocomplete="current-password"
            :placeholder="t('setting.old_password_placeholder')"
          >
        </label>
        <label class="lk-field">
          <span>{{ t('setting.new_password') }}</span>
          <input
            v-model="passwordForm.new_password"
            class="lk-settings-input"
            type="password"
            autocomplete="new-password"
            :placeholder="t('setting.new_password_placeholder')"
          >
        </label>
        <label class="lk-field">
          <span>{{ t('setting.confirm_password') }}</span>
          <input
            v-model="passwordForm.confirm_password"
            class="lk-settings-input"
            type="password"
            autocomplete="new-password"
            :placeholder="t('setting.confirm_password_placeholder')"
          >
        </label>
      </div>
      <div class="lk-card-actions between">
        <span class="lk-safety-tip"><ShieldCheck :size="14" />{{ t('setting.safety_tip') }}</span>
        <button type="button" class="lk-primary-btn" :disabled="passwordSaving" @click="savePassword">
          <Loader2 v-if="passwordSaving" :size="15" class="lk-spin" />
          <KeyRound v-else :size="15" />
          <span>{{ passwordSaving ? t('setting.submitting') : t('setting.change_password') }}</span>
        </button>
      </div>
    </section>
  </SettingsShell>
</template>

<style scoped>
.lk-card {
  padding: 22px 24px 24px;
  border: 1px solid var(--lk-border);
  border-radius: 18px;
  background: var(--lk-surface);
  box-shadow: 0 2px 10px rgb(15 23 42 / 3%);
}
.lk-card-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  margin-bottom: 20px;
}
.lk-card-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  flex: none;
  border-radius: 11px;
  background: color-mix(in srgb, var(--lk-accent) 12%, transparent);
  color: var(--lk-accent);
}
.lk-card-icon.blue {
  background: rgb(37 99 235 / 11%);
  color: #2563eb;
}
.lk-card-icon.amber {
  background: rgb(245 158 11 / 13%);
  color: #d97706;
}
.lk-card-head h2 {
  margin: 0;
  color: var(--lk-text);
  font-size: 15px;
  font-weight: 650;
}
.lk-card-head p {
  margin: 4px 0 0;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-card-loading {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-left: auto;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-profile-top {
  display: flex;
  align-items: center;
  gap: 18px;
  margin-bottom: 22px;
  padding: 16px;
  border-radius: 14px;
  background: var(--lk-surface-alt);
}
.lk-avatar-picker {
  position: relative;
  width: 76px;
  height: 76px;
  flex: none;
  overflow: hidden;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: linear-gradient(135deg, var(--lk-accent), #0ea5e9);
  color: #fff;
  cursor: pointer;
  box-shadow: 0 6px 18px color-mix(in srgb, var(--lk-accent) 22%, transparent);
}
.lk-avatar-picker img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.lk-avatar-fallback {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  font-size: 26px;
  font-weight: 600;
}
.lk-avatar-mask {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  background: rgb(15 23 42 / 55%);
  color: #fff;
  font-size: 10px;
  opacity: 0;
  transition: opacity 0.15s;
}
.lk-avatar-mask em {
  font-style: normal;
}
.lk-avatar-picker:hover .lk-avatar-mask,
.lk-avatar-picker:disabled .lk-avatar-mask {
  opacity: 1;
}
.lk-hidden-input {
  display: none;
}
.lk-profile-top-info {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 3px;
}
.lk-profile-top-info strong {
  color: var(--lk-text);
  font-size: 16px;
  font-weight: 650;
}
.lk-profile-top-info span {
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-profile-top-info em {
  margin-top: 3px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
  font-style: normal;
}
.lk-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}
.lk-field {
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.lk-field > span {
  color: var(--lk-text-soft);
  font-size: 12px;
  font-weight: 600;
}
.lk-field-full {
  grid-column: 1 / -1;
}
.lk-card-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  margin-top: 20px;
}
.lk-card-actions.between {
  justify-content: space-between;
  gap: 12px;
}
.lk-safety-tip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-primary-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 36px;
  padding: 0 16px;
  border: none;
  border-radius: 10px;
  background: var(--lk-accent);
  color: #fff;
  cursor: pointer;
  font-size: 13px;
  font-weight: 600;
  box-shadow: 0 4px 12px color-mix(in srgb, var(--lk-accent) 24%, transparent);
  transition: transform 0.15s, opacity 0.15s, box-shadow 0.15s;
}
.lk-primary-btn:hover:not(:disabled) {
  box-shadow: 0 6px 16px color-mix(in srgb, var(--lk-accent) 32%, transparent);
  transform: translateY(-1px);
}
.lk-primary-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.lk-info-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.lk-info-item {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 12px 14px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface-alt);
}
.lk-info-item span {
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-info-item strong {
  overflow: hidden;
  color: var(--lk-text);
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-spin {
  animation: lk-spin 0.9s linear infinite;
}
@keyframes lk-spin {
  to { transform: rotate(360deg); }
}
@media (max-width: 720px) {
  .lk-form-grid,
  .lk-info-grid {
    grid-template-columns: 1fr;
  }
  .lk-card-actions.between {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
