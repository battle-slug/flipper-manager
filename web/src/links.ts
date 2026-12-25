/** Where to read on. It holds nothing that was recorded, and opens only when somebody clicks it. */
export interface Link {
  text: string
  href: string
}

const link = (text: string, href: string): Link => ({ text, href })

/** An article of the English Wikipedia. */
export const wiki = (article: string, text = article): Link =>
  link(`${text} (Wikipedia)`, encodeURI(`https://en.wikipedia.org/wiki/${article.replaceAll(' ', '_')}`))

export const links = {
  // The Flipper and its receiver
  clock: link('Setting the clock of the Flipper', 'https://docs.flipper.net/zero/basics/settings'),
  frequencies: link('Frequencies by country (Flipper)', 'https://docs.flipper.net/zero/sub-ghz/frequencies'),
  raw: link('Raw signals on the Flipper', 'https://docs.flipper.net/zero/sub-ghz/read-raw'),
  format: link('The file format of recordings (Flipper)', 'https://github.com/flipperdevices/flipperzero-firmware/blob/dev/documentation/file_formats/SubGhzFileFormats.md'),
  card: link('SD cards for the Flipper', 'https://docs.flipper.net/zero/basics/sd-card'),
  specs: link('Technical data of the Flipper', 'https://docs.flipper.net/zero/development/hardware/tech-specs'),
  receiver: link('The receiver in the Flipper, CC1101 (Texas Instruments)', 'https://www.ti.com/product/CC1101'),
  // rtl_433
  program: link('rtl_433', 'https://github.com/merbanan/rtl_433'),
  devices: link('All devices that rtl_433 knows', 'https://triq.org/rtl_433/'),
  primer: link('A primer on radio signals (rtl_433)', 'https://triq.org/rtl_433/PRIMER.html'),
  analyse: link('How to analyse an unknown device (rtl_433)', 'https://triq.org/rtl_433/ANALYZE.html'),
  fields: link('What the names of values mean (rtl_433)', 'https://triq.org/rtl_433/DATA_FORMAT.html'),
  decoders: link('All decoders of rtl_433', 'https://github.com/merbanan/rtl_433/tree/master/src/devices'),
  collection: link('Public recordings of known devices (rtl_433)', 'https://github.com/merbanan/rtl_433_tests'),
  // Others
  keeloq: link('How such a remote control sends: a data sheet of its chip (Microchip, PDF)', 'https://ww1.microchip.com/downloads/en/DeviceDoc/21143C.pdf'),
  urh: link('Universal Radio Hacker', 'https://github.com/jopohl/urh'),
  catalogue: link('Signal Identification Wiki', 'https://www.sigidwiki.com/wiki/Signal_Identification_Guide'),
  periodic: link('How long devices may send in the USA (47 CFR 15.231)', 'https://www.law.cornell.edu/cfr/text/47/15.231'),
  hopping: link('Rules for 902 to 928 MHz in the USA (47 CFR 15.247)', 'https://www.law.cornell.edu/cfr/text/47/15.247'),
  europe: link('Rules for small senders in Europe (CEPT 70-03)', 'https://docdb.cept.org/document/845'),
  uv: link('The UV index (World Health Organization)', 'https://www.who.int/news-room/questions-and-answers/item/radiation-the-ultraviolet-(uv)-index'),
}
