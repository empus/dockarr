/** What each wizard step shows besides its checks. Steps come from the API; this adds the words and controls. */
export type StepAction = {
  action: string
  label: string
  keys: string
  confirm?: string
  /** Shown only when a check offers it as a fix (e.g. a macOS-only action). */
  onlyAsFix?: boolean
}

/** A group of settings, shown as one numbered stage with its own Save. */
export type FormStage = {
  title: string
  /** Shared settings by key. */
  global?: string[]
  /** Settings of the step's service by key. */
  keys?: string[]
  /** Another service whose settings the keys are, instead of the step's. */
  service?: string
  /** The stage is done only when all of its settings are filled in. Without
   *  it, only settings marked required need to be. */
  needed?: boolean
  /** Numbered instructions above the fields; {domain} is the saved domain. */
  steps?: string[]
  /** Outside pages that give the value, e.g. where to create a token. The
   *  first is the main way; the others are alternatives. */
  links?: { label: string; url: string }[]
  /** The Media share's stage: says where the share is mounted from, or
   *  offers to mount it. */
  mount?: boolean
}

export type StepConfig = {
  intro: string
  /** Shown as a list under the intro: a bold lead-in, then the rest of the sentence. */
  points?: [string, string][]
  /** The service whose settings the forms' keys are. */
  service?: string
  /** Settings to fill in, in order, before the step's actions. */
  forms?: FormStage[]
  /** Run in the last stage; the first is the step's main action. */
  actions: StepAction[]
  /** The last stage's title; by default the main action's label, or Check. */
  finish?: string
  /** Services whose web UIs this step links to, once running. */
  links?: string[]
  /** A step-specific panel: its own stage before the actions (the Plex
   *  panel brings all its stages, including the actions). */
  panel?: 'indexers' | 'vpn' | 'services' | 'plex' | 'domain' | 'livetv' | 'irc'
  panelTitle?: string
  /** Show the panel after the actions, when it needs what they deploy. */
  panelLast?: boolean
  /** The page that shows what this section sets up. */
  page?: { to: '/storage' | '/backups' | '/stack'; label: string }
}
