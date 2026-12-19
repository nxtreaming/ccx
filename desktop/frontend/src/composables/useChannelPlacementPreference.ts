import { ref } from 'vue'

export type NewChannelPlacement = 'top' | 'bottom'

const DEFAULT_PLACEMENT: NewChannelPlacement = 'top'

function loadPlacement(storageKey: string): NewChannelPlacement {
  try {
    const raw = localStorage.getItem(storageKey)
    return raw === 'bottom' ? 'bottom' : DEFAULT_PLACEMENT
  } catch {
    return DEFAULT_PLACEMENT
  }
}

function persistPlacement(storageKey: string, value: NewChannelPlacement) {
  try {
    localStorage.setItem(storageKey, value)
  } catch {
    // localStorage 不可用时仅保留当前进程内状态
  }
}

// 两项偏好各自持有独立的 ref 和存储键，切换一边不会写入另一边。
function createPlacementPreference(storageKey: string) {
  const placement = ref<NewChannelPlacement>(loadPlacement(storageKey))
  const setPlacement = (value: NewChannelPlacement) => {
    placement.value = value
    persistPlacement(storageKey, value)
  }
  return { placement, setPlacement }
}

const newChannel = createPlacementPreference('ccx-desktop-new-channel-placement')
const siteOnboarding = createPlacementPreference('ccx-desktop-site-onboarding-placement')

export function useChannelPlacementPreference() {
  return {
    newChannelPlacement: newChannel.placement,
    setNewChannelPlacement: newChannel.setPlacement
  }
}

/** 站点接入新建渠道的插入位置；与添加渠道同款开关，但偏好分开保存。 */
export function useSiteOnboardingPlacementPreference() {
  return {
    siteOnboardingPlacement: siteOnboarding.placement,
    setSiteOnboardingPlacement: siteOnboarding.setPlacement
  }
}
