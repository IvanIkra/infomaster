import {
  ListContainerProperty,
  ListItemContainerProperty,
  MenuContainerProperty,
  MenuItemProperty,
  TextContainerProperty,
} from '@evenrealities/even_hub_sdk'
import type { Deadline } from './api'
import { detailText, listNames } from './format'
import type { Strings } from './i18n'

export const MENU_REFRESH = 1

/** What a screen is, before the SDK's classes wrap it. */
export interface PageSpec {
  containerTotalNum: number
  listObject?: ListContainerProperty[]
  textObject?: TextContainerProperty[]
  menuObject: MenuContainerProperty
}

export type Screen =
  | { kind: 'message'; text: string }
  | { kind: 'list'; items: Deadline[]; shown: number }
  | { kind: 'detail'; items: Deadline[]; shown: number; index: number }

// The contextual menu is replaced wholesale by every rebuild, so every screen carries it.
const menu = (t: Strings) =>
  new MenuContainerProperty({ menuItems: [new MenuItemProperty({ itemName: t.refresh, itemID: MENU_REFRESH })] })

const text = (content: string) =>
  new TextContainerProperty({
    xPosition: 0,
    yPosition: 0,
    width: 576,
    height: 288,
    borderWidth: 0,
    borderColor: 5,
    paddingLength: 8,
    containerID: 1,
    containerName: 'text',
    content,
    isEventCapture: 1,
  })

export function build(screen: Screen, t: Strings): PageSpec {
  switch (screen.kind) {
    case 'message':
      return { containerTotalNum: 1, textObject: [text(screen.text)], menuObject: menu(t) }
    case 'detail':
      return { containerTotalNum: 1, textObject: [text(detailText(screen.items[screen.index], t))], menuObject: menu(t) }
    case 'list': {
      const { names } = listNames(screen.items, t)
      return {
        containerTotalNum: 1,
        listObject: [
          new ListContainerProperty({
            xPosition: 0,
            yPosition: 0,
            width: 576,
            height: 288,
            borderWidth: 0,
            borderColor: 5,
            paddingLength: 4,
            containerID: 1,
            containerName: 'list',
            isEventCapture: 1,
            itemContainer: new ListItemContainerProperty({
              itemCount: names.length,
              itemWidth: 0,
              isItemSelectBorderEn: 1,
              itemName: names,
            }),
          }),
        ],
        menuObject: menu(t),
      }
    }
  }
}

/** The loose shape of what the SDK delivers (fields of zero value arrive as undefined). */
export interface GlassesEvent {
  menuItemClickEvent?: { itemID?: number }
  listEvent?: { currentSelectItemIndex?: number; eventType?: number }
  textEvent?: { eventType?: number }
  sysEvent?: { eventType?: number }
}

export type Intent =
  | { kind: 'open'; index: number }
  | { kind: 'back' }
  | { kind: 'refresh' }
  | { kind: 'exit' }
  | { kind: 'foreground' }
  | { kind: 'teardown' }

/** Which of the user's gestures means what on this screen. */
export function route(event: GlassesEvent, screen: Screen): Intent | null {
  // A menu choice ignores which container captures input, so it comes first.
  if (event.menuItemClickEvent) {
    return (event.menuItemClickEvent.itemID ?? 0) === MENU_REFRESH ? { kind: 'refresh' } : null
  }
  if (event.listEvent) {
    if (screen.kind !== 'list' || (event.listEvent.eventType ?? 0) !== 0) return null
    const index = event.listEvent.currentSelectItemIndex ?? 0
    return index < screen.shown ? { kind: 'open', index } : null
  }
  if (event.textEvent) return null // swipes: the firmware scrolls a long text itself
  if (event.sysEvent) {
    switch (event.sysEvent.eventType ?? 0) {
      case 0: // a press on a text container
        if (screen.kind === 'detail') return { kind: 'back' }
        return screen.kind === 'message' ? { kind: 'refresh' } : null
      case 3: // a double press: back, or from the root the system's exit dialog
        return screen.kind === 'detail' ? { kind: 'back' } : { kind: 'exit' }
      case 4:
        return { kind: 'foreground' }
      case 6:
      case 7:
        return { kind: 'teardown' }
    }
  }
  return null
}
