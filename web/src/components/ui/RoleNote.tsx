import { useRole } from '../../api/useRole'
import { Icon } from './Icon'
import styles from './RoleNote.module.css'

/** Says what the signed-in role can't do here, in place of controls it can't use. */
export function RoleNote({ children }: { children: string }) {
  const { role } = useRole()
  return (
    <p className={styles.note}>
      <Icon name="lock" size={14} />
      <span>
        Your role ({role}) can't {children}.
      </span>
    </p>
  )
}
