// Dev server only (?widget=card or ?widget=expanded): the dashboard widget's layout, filled with the fixture's data,
// drawn as a page of the plugin. The simulator does not show widgets, and a widget's containers are a page's (the same
// font and pictures), so this is how the widget's look is tried before a build. Never in a package.
import { CreateStartUpPageContainer, ImageRawDataUpdate, type EvenAppBridge } from '@evenrealities/even_hub_sdk'
import fixture from '../public/widget/fixture.json'
import layout from '../public/widget/layout.json'

export async function showWidget(bridge: EvenAppBridge, view: 'card' | 'expanded'): Promise<void> {
  const page = layout[view]
  const data = fixture.response as Record<string, string>
  const textObject = page.textObject.map((t) => ({ ...t, content: data[t.containerName] || t.content || ' ' }))
  // The card is 352 wide on the dashboard: drawn here at the left of the 576 canvas.
  await bridge.createStartUpPageContainer(
    new CreateStartUpPageContainer({
      containerTotalNum: page.containerTotalNum,
      textObject: textObject.map((t, i) => ({ ...t, isEventCapture: i === 0 ? 1 : 0 })),
      imageObject: page.imageObject,
    } as never),
  )
  for (const img of page.imageObject) {
    const bytes = Array.from(atob(data[img.containerName]), (c) => c.charCodeAt(0))
    await bridge.updateImageRawData(new ImageRawDataUpdate({ containerID: img.containerID, containerName: img.containerName, imageData: bytes }))
  }
}
