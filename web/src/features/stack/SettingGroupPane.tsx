import { Link } from '@tanstack/react-router'
import { useSaveGlobal, type SettingView, type StackView } from '../../api/stack'
import { StepTools } from '../setup/StepTools'
import { SettingsForm } from './SettingsForm'
import { groupSettings, type SettingGroup } from './settingGroups'
import { savedValues, visible } from './settings'
import styles from './SharedSettings.module.css'

/** One group of shared settings: each section with its own Save, then (with tools) its Setup step's actions and
 *  checks. Without a title, the page around it names the group. */
export function SettingGroupPane({
  group,
  stack,
  title = true,
  tools = true,
}: {
  group: SettingGroup
  stack: StackView
  title?: boolean
  tools?: boolean
}) {
  const values = savedValues(stack.global)
  const sections = groupSettings(group, stack.global).filter((sec) => sec.settings.some((s) => visible(s, values)))
  return (
    <div className={styles.pane}>
      <div className={styles.paneHead}>
        <div>
          {title && <h3 className={styles.paneTitle}>{group.label}</h3>}
          <p className="muted">{group.about}</p>
        </div>
        <Link to="/setup" search={{ step: group.step }} className={styles.setupLink}>
          Open in Setup
        </Link>
      </div>
      {sections.map((sec) => (
        <section key={sec.title} className={styles.section} aria-label={sec.title}>
          <h4 className={styles.sectionTitle}>{sec.title}</h4>
          <SectionForm settings={sec.settings} all={stack.global} />
        </section>
      ))}
      {tools && <StepTools stepId={group.step} stack={stack} />}
    </div>
  )
}

/** A section's settings, saved on their own. */
function SectionForm({ settings, all }: { settings: SettingView[]; all: SettingView[] }) {
  const save = useSaveGlobal()
  return (
    <SettingsForm
      settings={settings}
      all={all}
      saving={save.isPending}
      error={save.error?.message}
      onSave={(v) => save.mutate(v)}
    />
  )
}
