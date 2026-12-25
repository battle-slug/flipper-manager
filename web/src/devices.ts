import { decoderFile, decoderVersion } from './decoders'
import type { Fact } from './facts'
import { alike, kindFrom, kinds, pressed } from './kinds'
import { type Link, links } from './links'
import type { Device, Shape, Signal } from './protocol'
import { explain } from './values'
import { listing, spell } from './words'

const kind = (device: Device) => kinds[kindFrom(device.decoder)]

export const kindOf = (device: Device): string => kind(device).name

/** What a device measures or says, in a few words. */
export const reading = ({ decoder, values }: Device): string =>
  values.map(({ name, value }) => explain(name, value, kindFrom(decoder)).brief).filter(Boolean).slice(0, 3).join(', ')

/** The page that describes the message of a model, and often its makers. Its address comes from a list, not from the recording. */
function described(model: string): Link {
  const file = decoderFile(model)
  return file
    ? { text: 'How this device sends: its decoder in rtl_433', href: `https://github.com/merbanan/rtl_433/blob/${decoderVersion}/src/devices/${file}.c` }
    : links.decoders
}

/** Explains a message that has been read: the device, its kind and all its values. The shape is that of the recording. */
export function deviceFacts(device: Device, shape: Shape | null = null): Fact[] {
  const { model, decoder, own, times, values } = device
  const checked = values.some(({ name }) => name === 'mic')
  // rtl_433 reports the packets of some devices one by one, and those of others as one message.
  const same = shape?.same ?? 1
  const again =
    times > 1
      ? `The same message was there ${times} times in this recording`
      : same > 1
        ? `${same} packets in this recording say the same`
        : 'The message was there only once'
  return [
    {
      name: 'Device',
      value: model,
      about: `${own ? 'The manager itself has read the message, without rtl_433. This is what it knows' : 'The program rtl_433 on your Mac has recognised the message. This is what it says'} about such devices: ${decoder}. Makers sell the same electronics under many names, so yours may be called something else.`,
      meaning:
        times > 1 || same > 1 || checked
          ? `${again}${checked ? ', and its checksum is right' : ''}, so it is hardly a coincidence.`
          : own
            ? `${again}, but its form is so special that it is hardly a coincidence.`
            : `${again}, and it has no checksum. That can be a coincidence, because noise looks like a message now and then. Wait and see whether it comes again.`,
      links: own ? [links.keeloq, links.program] : [described(model), links.program],
    },
    { name: 'Kind', value: kindOf(device), about: kind(device).about, meaning: '', links: kind(device).links },
    // First what it has measured or done, then the rest, such as its number.
    ...values.map(({ name, value }) => explain(name, value, kindFrom(decoder))).sort((a, b) => Number(!a.brief) - Number(!b.brief)),
  ]
}

/** Says what an unknown signal could be, going by the known devices that send in the same way. */
export function guess(signal: Signal, shape: Shape): Fact {
  const like = alike(signal, shape)
  const all = like.reduce((sum, [, count]) => sum + count, 0)
  const [first, most = 0] = like[0] ?? []
  const parts = like.map(([kind, count]) => (count === 1 ? `1 is ${kinds[kind].one}` : `${count} are ${kinds[kind].many}`))
  const noise = shape.coding === 'none' && all < 5
  const held = shape.coding !== 'none' && shape.same * 2 > shape.packets && signal.length >= pressed
  return {
    name: 'What it could be',
    value: noise ? 'probably no message at all' : held ? `probably ${kinds.remote.one}` : all < 5 || most < all * 0.4 ? 'hard to say' : `${most < all * 0.75 ? 'perhaps' : 'probably'} ${kinds[first!].one}`,
    about: 'Nobody has named this signal, so this is a guess. The people behind rtl_433 collect recordings of devices that they know. The manager compares how those send: AM or FM, the frequency, where the bits are, and about how many. Most of the collection are sensors, so a remote control or a key is likelier than it says.',
    meaning: noise
      ? 'The lengths have no pattern. Noise and several senders at once look like that.'
      : held
        ? `It sent the same for ${spell(signal.length)}. Sensors are done after about a second, so somebody has probably kept a button pressed.`
        : all === 0
          ? 'None of the models in the collection sends like this.'
          : all === 1
            ? `Only one model in the collection sends like this: ${kinds[first!].one}.`
            : all < 5
              ? `Only ${all} of the models in the collection send like this: ${listing(parts)}.`
              : `Of the ${all} models that send like this, ${listing(parts)}.`,
    links: [links.collection, links.devices, links.catalogue, links.analyse],
  }
}
