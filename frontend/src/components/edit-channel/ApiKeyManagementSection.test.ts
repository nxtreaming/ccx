// @vitest-environment jsdom
/* eslint-disable vue/one-component-per-file, vue/require-prop-types */
import { mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import ApiKeyManagementSection from './ApiKeyManagementSection.vue'

vi.mock('../../i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) => (params ? `${key}:${JSON.stringify(params)}` : key)
  })
}))

const box = defineComponent({
  setup(_, { slots }) {
    return () => h('div', [slots.prepend?.(), slots.default?.(), slots.append?.()])
  }
})
const tooltip = defineComponent({
  setup(_, { slots }) {
    return () => h('div', slots.activator?.({ props: {} }))
  }
})
const button = defineComponent({
  emits: ['click'],
  setup(_, { slots, emit }) {
    return () => h('button', { onClick: () => emit('click') }, slots.default?.())
  }
})
const field = defineComponent({
  props: ['label', 'modelValue', 'placeholder', 'hint'],
  emits: ['update:modelValue'],
  setup: () => () => h('input')
})

function renderSection(props: Record<string, unknown> = {}) {
  return mount(ApiKeyManagementSection, {
    props: {
      apiKeys: ['sk-a', 'sk-b'],
      disabledKeys: [],
      keyModelsStatus: new Map(),
      isEditing: true,
      restoringKey: '',
      ...props
    },
    global: {
      stubs: {
        VCard: box,
        VCardTitle: box,
        VCardText: box,
        VList: box,
        VListItem: box,
        VListItemTitle: box,
        VListItemSubtitle: box,
        VChip: box,
        VIcon: box,
        VAlert: box,
        VTooltip: tooltip,
        VBtn: button,
        VTextField: field
      }
    }
  })
}

function rateLimitField(wrapper: ReturnType<typeof renderSection>, label: string) {
  const input = wrapper.findAllComponents(field).find(item => item.props('label') === label)
  expect(input).toBeDefined()
  return input!
}

const RPM_LABEL = 'channelEditor.auth.keyRateLimit.rpm.label'
const CONCURRENT_LABEL = 'channelEditor.auth.keyRateLimit.maxConcurrent.label'

describe('Key 管理区单 Key 限速', () => {
  it('默认收起，点击按钮只展开对应 Key 的编辑区，再点收起', async () => {
    const wrapper = renderSection()
    expect(wrapper.find('[data-testid="key-rate-limit-editor"]').exists()).toBe(false)

    const toggles = wrapper.findAll('[data-testid="key-rate-limit-toggle"]')
    expect(toggles).toHaveLength(2)
    await toggles[1].trigger('click')
    expect(wrapper.findAll('[data-testid="key-rate-limit-editor"]')).toHaveLength(1)

    await toggles[1].trigger('click')
    expect(wrapper.find('[data-testid="key-rate-limit-editor"]').exists()).toBe(false)
  })

  it('修改 RPM 与并发时提交全局限速草稿，保留该 Key 的共用渠道信息', async () => {
    const sharedWith = [{ protocol: 'responses', channelUid: 'r1', channelName: 'codex' }]
    const wrapper = renderSection({ keyRateLimits: [{ key: 'sk-a', sharedWith }] })
    await wrapper.findAll('[data-testid="key-rate-limit-toggle"]')[0].trigger('click')

    rateLimitField(wrapper, RPM_LABEL).vm.$emit('update:modelValue', '4')
    rateLimitField(wrapper, CONCURRENT_LABEL).vm.$emit('update:modelValue', '3')

    expect(wrapper.emitted('update:keyRateLimits')).toEqual([
      [[{ key: 'sk-a', sharedWith, rpm: 4 }]],
      [[{ key: 'sk-a', sharedWith, maxConcurrent: 3 }]]
    ])
    expect(wrapper.emitted('update:apiKeyConfigs')).toBeUndefined()
  })

  it('清空已设置的值会删除字段；未设置的 Key 清空不提交', async () => {
    const wrapper = renderSection({ keyRateLimits: [{ key: 'sk-a', rpm: 4 }] })
    const toggles = wrapper.findAll('[data-testid="key-rate-limit-toggle"]')

    await toggles[0].trigger('click')
    rateLimitField(wrapper, RPM_LABEL).vm.$emit('update:modelValue', null)
    await toggles[1].trigger('click')
    rateLimitField(wrapper, RPM_LABEL).vm.$emit('update:modelValue', null)

    expect(wrapper.emitted('update:keyRateLimits')).toEqual([[[{ key: 'sk-a' }]]])
  })

  it('与其他渠道共用的 Key 显示共用标签，编辑区列出共用渠道', async () => {
    const wrapper = renderSection({
      keyRateLimits: [
        {
          key: 'sk-b',
          rpm: 4,
          sharedWith: [
            { protocol: 'messages', channelUid: 'm1', channelName: 'glm-m' },
            { protocol: 'responses', channelUid: 'r1', channelName: '' }
          ]
        }
      ]
    })
    expect(wrapper.findAll('[data-testid="key-shared-chip"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('channelCard.keySharedChannels:{"count":2}')

    await wrapper.findAll('[data-testid="key-rate-limit-toggle"]')[1].trigger('click')
    const shared = wrapper.find('[data-testid="key-rate-limit-shared"]')
    expect(shared.text()).toContain('app.tabs.messages · glm-m')
    expect(shared.text()).toContain('app.tabs.responses · r1')
  })

  it('新建渠道时不提供 Key 限速入口', () => {
    const wrapper = renderSection({ isEditing: false })
    expect(wrapper.find('[data-testid="key-rate-limit-toggle"]').exists()).toBe(false)
  })

  it('RPM 占位显示沿用的渠道值；渠道未设 RPM 时显示不限', async () => {
    const withChannelRpm = renderSection({ channelRateLimitRpm: 4 })
    await withChannelRpm.findAll('[data-testid="key-rate-limit-toggle"]')[0].trigger('click')
    expect(rateLimitField(withChannelRpm, RPM_LABEL).props('placeholder')).toBe(
      'channelEditor.auth.keyRateLimit.rpm.inherit:{"count":4}'
    )

    const withoutChannelRpm = renderSection({ channelRateLimitRpm: null })
    await withoutChannelRpm.findAll('[data-testid="key-rate-limit-toggle"]')[0].trigger('click')
    expect(rateLimitField(withoutChannelRpm, RPM_LABEL).props('placeholder')).toBe(
      'channelEditor.auth.keyRateLimit.rpm.unlimited'
    )
  })

  it('Key 行以标签显示全局限速，不读取 apiKeyConfigs 中的旧字段', () => {
    const wrapper = renderSection({
      keyRateLimits: [{ key: 'sk-b', rpm: 6, maxConcurrent: 4 }],
      apiKeyConfigs: [{ key: 'sk-a', rateLimitRpm: 9 }]
    })
    expect(wrapper.text()).not.toContain('channelCard.keyRpmLimit:{"count":9}')
    expect(wrapper.text()).toContain('channelCard.keyRpmLimit:{"count":6}')
    expect(wrapper.text()).toContain('channelCard.keyConcurrencyLimit:{"count":4}')
  })

  it('编辑区内的按键不冒泡到列表，避免列表的方向键导航抢走焦点', async () => {
    const wrapper = renderSection()
    await wrapper.findAll('[data-testid="key-rate-limit-toggle"]')[0].trigger('click')
    const listKeydown = vi.fn()
    wrapper.element.addEventListener('keydown', listKeydown)

    await rateLimitField(wrapper, RPM_LABEL).trigger('keydown', { key: 'ArrowUp' })

    expect(listKeydown).not.toHaveBeenCalled()
  })
})
