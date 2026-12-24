// Kennung des Systems: Farbmarke, Name und Umgebung. Die Farbe steht nie allein; Produktiv ist ausgeschrieben.
import React from 'react'
import { useT } from '../i18n'
import { systemColor, type SystemEntry } from '../stores/systemsStore'

export const SystemTag: React.FC<{ system: Pick<SystemEntry, 'name' | 'color'> & { env?: SystemEntry['env'] } }> = ({ system }) => {
  const t = useT()
  return (
    <span className="sap-system" data-system-color={systemColor(system)}>
      <span className="sap-system-mark" aria-hidden="true" />
      <span className="sap-system-name">{system.name}</span>
      {system.env && <span className={`sap-badge sap-badge-${system.env}`}>{system.env === 'PROD' ? t('envProduction') : system.env}</span>}
    </span>
  )
}
