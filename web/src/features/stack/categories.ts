/** Display names for the catalog's service categories. */
export const categoryLabels: Record<string, string> = {
  vpn: 'VPN',
  download: 'Download clients',
  indexer: 'Indexers',
  media: 'Library',
  server: 'Media server',
  livetv: 'Live TV',
  subtitles: 'Subtitles',
  requests: 'Requests',
  edge: 'Domain & remote access',
  monitoring: 'Monitoring',
  maintenance: 'Automation',
}

/** Categories whose services work as a set, so one switch turns them all on
 *  or off; each still has its own switch. */
export const groupedCategories = new Set(['livetv'])
