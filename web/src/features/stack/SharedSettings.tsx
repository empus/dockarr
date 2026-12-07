import { useState } from 'react'
import type { StackView } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Collapsible } from '../../components/ui/Collapsible'
import { SettingGroupPane } from './SettingGroupPane'
import { groupSettings, settingGroups, type SettingGroup } from './settingGroups'
import { filled, savedValues, visible } from './settings'
import styles from './SharedSettings.module.css'

const groupKey = 'dockarr.stack.group'

function rememberedGroup() {
  try {
    return localStorage.getItem(groupKey) ?? settingGroups[0].id
  } catch {
    return settingGroups[0].id
  }
}

/** How many of a group's required settings are still empty. */
function missing(g: SettingGroup, stack: StackView) {
  const values = savedValues(stack.global)
  return groupSettings(g, stack.global)
    .flatMap((sec) => sec.settings)
    .filter((s) => s.required && visible(s, values) && !filled(s)).length
}

/** The settings every service shares, in groups: closed by default, with a line about each group while closed. */
export function SharedSettings({ stack }: { stack: StackView }) {
  const [current, setCurrent] = useState(rememberedGroup)
  const pick = (id: string) => {
    setCurrent(id)
    try {
      localStorage.setItem(groupKey, id)
    } catch {
      // private mode: remembered for this page only
    }
  }
  const group = settingGroups.find((g) => g.id === current) ?? settingGroups[0]
  const v = (key: string) => {
    const s = stack.global.find((g) => g.key === key)
    return s?.type === 'secret' ? (s.isSet ? 'set' : '') : (s?.value ?? '')
  }
  const toFix = settingGroups.reduce((n, g) => n + missing(g, stack), 0)
  const summary = (
    <>
      {toFix > 0 && <Badge tone="err">{toFix} to fill in</Badge>}{' '}
      {settingGroups
        .map((g) => [g.label, g.summary(v)])
        .filter(([, s]) => s)
        .map(([label, s]) => `${label}: ${s}`)
        .join(' · ')}
    </>
  )

  return (
    <Collapsible
      title={`Shared settings · ${settingGroups.length} groups`}
      summary={summary}
      storeKey="dockarr.stack.sharedSettings"
      shortcut="e"
    >
      <div className={styles.layout}>
        <nav aria-label="Shared settings groups">
          <ul className={styles.nav}>
            {settingGroups.map((g) => {
              const n = missing(g, stack)
              return (
                <li key={g.id}>
                  <button
                    type="button"
                    className={g.id === group.id ? `${styles.item} ${styles.active}` : styles.item}
                    aria-current={g.id === group.id ? 'true' : undefined}
                    onClick={() => pick(g.id)}
                  >
                    <span>{g.label}</span>
                    {n > 0 && <Badge tone="err">{n}</Badge>}
                  </button>
                </li>
              )
            })}
          </ul>
        </nav>
        <SettingGroupPane key={group.id} group={group} stack={stack} />
      </div>
    </Collapsible>
  )
}
