import { registerAdminExtension } from './registry'
import { tokenhubAdminExtension } from './tokenhub'

registerAdminExtension(tokenhubAdminExtension)

export * from './registry'
