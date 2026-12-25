import { expect, test } from 'vitest'
import { decoderFile } from './decoders'
import { deviceFacts, guess, kindOf, reading } from './devices'
import type { Device, Shape, Signal } from './protocol'
import { garage, thermometer, unknown } from './recorded'

const device = (values: Record<string, unknown>, others: Partial<Device> = {}): Device => ({
  ...thermometer, values: Object.entries(values).map(([name, value]) => ({ name, value })), ...others,
})
/** A tyre sensor, whose pressure and temperature mean something else than the weather's. */
const tyre = { model: 'Toyota', decoder: 'Toyota TPMS' }

test('explains a device, its kind and every value that it sent, first what it has measured', () => {
  expect(deviceFacts(thermometer).map(({ name, value }) => `${name}: ${value}`)).toEqual([
    'Device: Nexus-TH',
    'Kind: Weather sensor',
    'Temperature: 21.5 °C',
    'Humidity: 45%',
    'Number of the device: 165',
    'Channel: 1',
    'Battery: fine',
  ])
})

test('says how sure the name is', () => {
  const sure = (others: Partial<Device>) => deviceFacts({ ...thermometer, ...others })[0]!.meaning
  expect(sure({ times: 12 })).toContain('12 times in this recording, so it is hardly a coincidence')
  expect(sure({ times: 1 })).toContain('only once')
  expect(sure({ times: 1 })).toContain('coincidence')
  expect(sure({ times: 1, values: [{ name: 'mic', value: 'CRC' }] })).toContain('its checksum is right')
  // rtl_433 may report many equal packets as one message.
  const { shape } = unknown({ packets: 15, same: 10 })
  expect(deviceFacts({ ...thermometer, times: 1 }, shape)[0]!.meaning).toBe('10 packets in this recording say the same, so it is hardly a coincidence.')
  expect(deviceFacts({ ...thermometer, times: 1 }, { ...shape!, same: 1 })[0]!.meaning).toContain('only once')
  expect(sure({ times: 1, own: true })).toContain('only once, but its form is so special that it is hardly a coincidence')
})

test('says which program has read the message, and where its form is described', () => {
  const [known, own] = [thermometer, garage].map((device) => deviceFacts(device)[0]!)
  expect(known!.about).toContain('The program rtl_433 on your Mac has recognised the message')
  expect(own!.about).toContain('The manager itself has read the message, without rtl_433')
  expect(own!.about).toContain('such as Microchip HCS200, HCS300 and HCS301')
  expect(own!.links[0]!.href).toBe('https://ww1.microchip.com/downloads/en/DeviceDoc/21143C.pdf')
})

test('explains a remote control with a changing code', () => {
  const facts = deviceFacts(garage)
  expect(facts.map(({ name, value }) => `${name}: ${value}`)).toEqual([
    'Device: KeeLoq remote',
    'Kind: Key with a changing code',
    'Button: 5',
    'Number of the device: 1234567',
    'Battery: fine',
    'Repeated: no',
    'Encrypted part: 9A3C51E6',
  ])
  expect(facts[1]!.about).toContain('a garage')
  expect(facts[2]!.meaning).toContain('four inputs count 1, 2, 4 and 8')
  expect(reading(garage)).toBe('button 5')
})

test('links a model to the decoder that describes it', () => {
  const address = (model: string) => deviceFacts({ ...thermometer, model })[0]!.links[0]!.href
  expect(address('Nexus-TH')).toBe('https://github.com/merbanan/rtl_433/blob/25.12/src/devices/nexus.c')
  expect(address('Something-New')).toBe('https://github.com/merbanan/rtl_433/tree/master/src/devices')
  expect(decoderFile('Honeywell-Security')).toBe('honeywell')
})

test.each([
  ['Nexus, FreeTec NC-7345 temperature/humidity sensor', 'Weather sensor'],
  ['Fine Offset Electronics, WH2, WH5, Telldus Temperature/Humidity/Rain Sensor', 'Weather sensor'],
  ['Oil Ultrasonic SMART FSK', 'Meter'],
  ['Efergy e2 classic', 'Meter'],
  ['ERT Interval Data Message (IDM)', 'Meter'],
  ['Citroen TPMS', 'Tyre sensor'],
  ['Honeywell Door/Window Sensor, 2Gig DW10/DW11, RE208 repeater', 'Alarm sensor'],
  ['Interlogix GE UTC Security Devices', 'Alarm sensor'],
  ['Microchip HCS200/HCS300 KeeLoq Hopping Encoder based remotes', 'Key with a changing code'],
  ['Generic Remote SC226x EV1527', 'Remote control or switch'],
  ['Elro DB286A Doorbell', 'Remote control or switch'],
  ['CED7000 Shot Timer', 'Device of another kind'],
])('knows what kind of device %s is', (decoder, kind) => {
  expect(kindOf({ ...thermometer, decoder })).toBe(kind)
})

test.each<[string, unknown, string, string, Partial<Device>?]>([
  ['temperature_C', -11, 'Temperature: −11 °C', 'freezer'],
  ['temperature_C', -3.5, 'Temperature: −3.5 °C', '25.7 °F'],
  ['temperature_C', 5, 'Temperature: 5 °C', 'refrigerator'],
  ['temperature_C', 14, 'Temperature: 14 °C', 'cellar'],
  ['temperature_C', 21.5, 'Temperature: 21.5 °C', 'heated room'],
  ['temperature_C', 35, 'Temperature: 35 °C', 'summer'],
  ['temperature_C', 80, 'Temperature: 80 °C', 'heating'],
  ['temperature_F', 70.7, 'Temperature: 70.7 °F', '21.5 °C'],
  ['temperature_2_C', 21, 'Temperature 2: 21 °C', 'heated room'],
  ['temperature_C', 38, 'Temperature: 38 °C', 'inside the tyre', tyre],
  ['humidity', 20, 'Humidity: 20%', 'Dry'],
  ['humidity', 45, 'Humidity: 45%', 'comfortable'],
  ['humidity', 65, 'Humidity: 65%', 'Damp'],
  ['humidity', 90, 'Humidity: 90%', 'outside'],
  ['humidity', 'LOW', 'Humidity: LOW', ''],
  ['moisture', 'dry', 'Soil moisture: dry', ''],
  ['moisture', 12, 'Soil moisture: 12%', 'Dry'],
  ['moisture', 40, 'Soil moisture: 40%', 'moist'],
  ['moisture', 80, 'Soil moisture: 80%', 'Wet'],
  ['battery_ok', 1, 'Battery: fine', 'Nothing to do'],
  ['battery_ok', 0, 'Battery: low', 'new battery'],
  ['battery_ok', 0.4, 'Battery: 40%', 'full'],
  ['battery_ok', 'weak', 'Battery: weak', ''],
  ['battery_pct', 80, 'Battery: 80%', 'full'],
  ['battery_mV', 2900, 'Voltage of the battery: 2,900 mV', '3 V when new'],
  ['battery_V', 2.9, 'Voltage of the battery: 2.9 V', '3 V when new'],
  ['id', '1a2b3c', 'Number of the device: 1a2b3c', ''],
  ['channel', 3, 'Channel: 3', ''],
  ['mic', 'CRC', 'Checksum: CRC', 'right'],
  ['pressure_kPa', 220, 'Pressure: 220 kPa', '32 psi', tyre],
  ['pressure_kPa', 150, 'Pressure: 150 kPa', 'too low for most cars', tyre],
  ['pressure_kPa', 800, 'Pressure: 800 kPa', 'lorry', tyre],
  ['pressure_PSI', 32, 'Pressure: 32 psi', '2.2 bar', tyre],
  ['pressure_hPa', 1030, 'Air pressure: 1,030 hPa', 'High'],
  ['pressure_hPa', 1013, 'Air pressure: 1,013 hPa', 'average'],
  ['pressure_hPa', 990, 'Air pressure: 990 hPa', 'Low'],
  ['pressure_hPa', 840, 'Air pressure: 840 hPa', 'not converted to sea level'],
  ['wind_avg_km_h', 0, 'Wind: 0 km/h', 'calm'],
  ['wind_avg_km_h', 25, 'Wind: 25 km/h', 'force 4'],
  ['wind_avg_m_s', 25, 'Wind: 25 m/s', 'force 10'],
  ['wind_max_m_s', 40, 'Strongest gust: 40 m/s', 'force 12'],
  ['wind_avg_mi_h', 10, 'Wind: 10 mph', 'force 3'],
  ['wind_avg', 'gusty', 'Wind: gusty', ''],
  ['wind_dir', 'NNE', 'Direction of the wind: NNE', ''],
  ['wind_dir_deg', 0, 'Direction of the wind: 0°', 'north'],
  ['wind_dir_deg', 230, 'Direction of the wind: 230°', 'southwest'],
  ['wind_dir_deg', 350, 'Direction of the wind: 350°', 'north'],
  ['rain_mm', 123.4, 'Rain: 123.4 mm', 'litres on every square metre'],
  ['rain_in', 2, 'Rain: 2 in', '50.8 mm'],
  ['rain_raw', 77, 'Rain: 77', ''],
  ['rain_rate_in_h', 1, 'Rain per hour: 1 in/h', 'Heavy'],
  ['rain_rate_mm_h', 0, 'Rain per hour: 0 mm/h', 'no rain'],
  ['rain_rate_mm_h', 1.5, 'Rain per hour: 1.5 mm/h', 'Light'],
  ['rain_rate_mm_h', 5, 'Rain per hour: 5 mm/h', 'Moderate'],
  ['rain_rate_mm_h', 20, 'Rain per hour: 20 mm/h', 'Heavy'],
  ['uvi', 2, 'UV index: 2', 'Low'],
  ['uv', 5, 'UV index: 5', 'Moderate'],
  ['uvi', 7, 'UV index: 7', 'High'],
  ['uvi', 9, 'UV index: 9', 'Very high'],
  ['uvi', 11, 'UV index: 11', 'Extreme'],
  ['light_lux', 0, 'Light: 0 lx', 'dark'],
  ['light_lux', 300, 'Light: 300 lx', 'lit room'],
  ['light_lux', 5000, 'Light: 5,000 lx', 'overcast'],
  ['light', 3, 'Light: 3', ''],
  ['light_klx', 90, 'Light: 90 klx', 'sun'],
  ['button', 2, 'Button: 2', ''],
  ['button_str', 'on', 'Button: on', ''],
  ['state', 'open', 'State: open', ''],
  ['contact_open', 1, 'Contact: open', 'open'],
  ['contact_open', 'unsure', 'Contact: unsure', ''],
  ['reed_open', 0, 'Contact: closed', 'closed'],
  ['tamper', 1, 'Tampering: yes', 'opened'],
  ['tamper', 0, 'Tampering: no', ''],
  ['alarm', 1, 'Alarm: yes', ''],
  ['alarm', 'none', 'Alarm: none', ''],
  ['encrypted', 'abcd', 'Encrypted part: abcd', ''],
  ['code', 'abcd', 'Message: abcd', ''],
  ['counter', 17, 'Counter: 17', ''],
  ['sequence', 17, 'Counter: 17', ''],
  ['learn', 1, 'Pairing: yes', ''],
  ['pairing', 0, 'Pairing: no', ''],
  ['radio_clock', '2026-12-25T10:51:37', 'Clock of the device: 2026-12-25T10:51:37', ''],
  ['power_W', 1500, 'Power: 1,500 W', 'kettle'],
  ['power_kW', 2.4, 'Power: 2.4 kW', 'kettle'],
  ['power_W', 40, 'Power: 40 W', 'lamps'],
  ['power_W', 400, 'Power: 400 W', 'household'],
  ['energy_kWh', 12_345.6, 'Energy: 12,345.6 kWh', ''],
  ['current_A', 6.5, 'Current: 6.5 A', ''],
  ['voltage_V', 230, 'Voltage: 230 V', ''],
  ['consumption_data', 123_456, 'Meter reading: 123,456', ''],
  ['pm2_5_ug_m3', 8, 'Fine dust PM2.5: 8 µg/m³', 'Clean'],
  ['pm2_5_ug_m3', 30, 'Fine dust PM2.5: 30 µg/m³', 'More than'],
  ['co2_ppm', 700, 'Carbon dioxide: 700 ppm', 'Fresh'],
  ['co2_ppm', 1500, 'Carbon dioxide: 1,500 ppm', 'Open a window'],
  ['depth_cm', 80, 'Distance to the liquid: 80 cm', ''],
  ['strike_count', 4, 'Lightning strikes: 4', ''],
  ['storm_dist_km', 14, 'Distance of the storm: 14 km', ''],
  ['test', 0, 'Test: no', ''],
  ['repeat', 1, 'Repeated: yes', ''],
  ['type', 'TH', 'Type: TH', ''],
  ['msg_type', 3, 'Type: 3', ''],
  ['flags', '40', 'Flags: 40', ''],
  ['unknown_1', '7f', 'Unexplained part: 7f', ''],
  ['house_code', 5, 'Code of the house: 5', ''],
  ['unit', 2, 'Unit: 2', ''],
  ['wobble_m_s', 3, 'Wobble: 3 m/s', ''],
  ['wobble_L', 3, 'Wobble: 3 l', ''],
  ['something_odd', { a: 1 }, 'Something odd: {"a":1}', ''],
  ['list', [1, 2], 'List: 1, 2', ''],
  ['nothing', null, 'Nothing: –', ''],
])('explains the value %s = %o', (name, value, line, meaning, others = {}) => {
  const fact = deviceFacts(device({ [name]: value }, others)).at(-1)!
  expect(`${fact.name}: ${fact.value}`).toBe(line)
  expect(fact.meaning).toContain(meaning)
  expect(fact.about.length).toBeGreaterThan(60)
  expect(fact.links.length).toBeGreaterThan(0)
})

test('sums up what a device measures in a few words', () => {
  expect(reading(thermometer)).toBe('21.5 °C, 45%')
  expect(reading(device({ id: 5, pressure_kPa: 220, temperature_C: 30, battery_ok: 0, flags: 'ff' }, tyre))).toBe('220 kPa, 30 °C, battery low')
  expect(reading(device({ id: 5, state: 'open', battery_ok: 1 }))).toBe('open')
  expect(reading(device({ id: 5, contact_open: 0, tamper: 1 }))).toBe('closed, tampered with')
  expect(reading(device({ id: 5, button: 2 }))).toBe('button 2')
  expect(reading(device({ id: 5, event: 3 }))).toBe('event 3')
  expect(reading(device({ model: 5, pressure_kPa: 101 }))).toBe('101 kPa')
  expect(reading(device({ temperature_C: 1, humidity: 2, wind_avg_km_h: 3, rain_mm: 4, uvi: 5 }))).toBe('1 °C, 2%, 3 km/h')
  expect(reading(device({ id: 5 }))).toBe('')
})

test.each<[Partial<Shape>, Partial<Signal>, string, string]>([
  [{ coding: 'pauses', bits: 36 }, {}, 'probably a weather sensor', 'Of the 16 models that send like this, 14 are weather sensors, 1 is a meter and 1 is an alarm sensor.'],
  [{ coding: 'levels' }, { band: '315.00', fm: true }, 'perhaps a tyre sensor', 'Of the 25 models that send like this, 11 are tyre sensors'],
  [{ coding: 'changes', bits: 100 }, { band: '868.35', fm: true }, 'perhaps a meter', 'Of the 14 models that send like this, 7 are meters'],
  [{ coding: 'changes', bits: 60 }, {}, 'hard to say', 'Of the 14 models that send like this, 4 are'],
  [{ coding: 'pulses', bits: 10 }, {}, 'hard to say', 'None of the models'],
  [{ coding: 'pulses', bits: 24 }, {}, 'hard to say', 'Only 4 of the models in the collection send like this: 2 are remote controls, 1 is a weather sensor and 1 is an alarm sensor.'],
  [{ coding: 'pulses', bits: 10 }, { band: '868.35' }, 'hard to say', 'None of the models'],
  [{ coding: 'changes', bits: 24 }, { fm: true }, 'hard to say', 'Only one model in the collection sends like this: a remote control.'],
  [{ coding: 'none', step: 0, bits: 0 }, {}, 'probably no message at all', ''],
  // The same for so long: somebody holds a button down.
  [{ coding: 'pulses', bits: 111, packets: 26, same: 14 }, { length: 2892 }, 'probably a remote control', 'It sent the same for 2.9 seconds.'],
  [{ coding: 'pauses', bits: 36 }, { length: 1500 }, 'probably a remote control', 'kept a button pressed'],
  [{ coding: 'pauses', bits: 36 }, { length: 1499 }, 'probably a weather sensor', 'Of the 16 models'],
  [{ coding: 'pauses', bits: 36, packets: 26, same: 13 }, { length: 2892 }, 'probably a weather sensor', 'Of the 16 models'],
  [{ coding: 'none', step: 0, bits: 0 }, { length: 2892 }, 'probably no message at all', ''],
])('guesses what an unknown signal is from what usually sends like that: %o %o', (shape, others, value, meaning) => {
  const signal = unknown(shape, others)
  const fact = guess(signal, signal.shape!)
  expect(fact.value).toBe(value)
  expect(`${fact.about} ${fact.meaning}`).toContain(meaning)
  expect(fact.links.length).toBeGreaterThan(1)
})

test('puts nothing into a link that was recorded', () => {
  const secret = device({ id: 987654, temperature_C: 12.3, code: 'c0ffee', depth_cm: 777, anything: 'deadbeef' }, { model: 'Unheard-Of' })
  const facts = [...deviceFacts(secret), guess(unknown(), unknown().shape!)]
  for (const { href } of facts.flatMap(({ links }) => links)) {
    expect(href).toMatch(/^https:\/\//)
    expect(href).not.toMatch(/987654|12\.3|c0ffee|777|deadbeef|Unheard/)
  }
})
