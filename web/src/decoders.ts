/** The version of rtl_433 that the names are from. A link to it can't break. */
export const decoderVersion = '25.12'

/**
 * Which file of rtl_433's sources knows which models. Each file describes the
 * message, and often the makers and the device. Names only, first the file, then
 * its models.
 */
const files = `
  abmt Basics-Meat
  acurite Acurite-3n1 Acurite-515 Acurite-590TX Acurite-5n1 Acurite-6045M Acurite-606TX Acurite-609TXC Acurite-985 Acurite-986 Acurite-Atlas Acurite-Leak Acurite-Optimus Acurite-Rain Acurite-Rain899 Acurite-Tower
  acurite_01185m Acurite-01185M
  akhan_100F14 Akhan-100F14
  alecto AlectoV1-Rain AlectoV1-Temperature AlectoV1-Wind
  ambient_weather Ambientweather-F007TH
  ambientweather_tx8300 AmbientWeather-TX8300
  ambientweather_wh31e AmbientWeather-WH31E EcoWitt-WH40 EcoWitt-WN20 EcoWitt-WS68
  ant_antplus Garmin-ANT
  apator_metra_eitn30 ApatorMetra-EITN30
  apator_metra_erm30 ApatorMetra-ERM30
  arad_ms_meter AradMsMeter-Dialog3G
  archos_tbh Archos-TBH
  arexx_ml Arexx-ML
  atech_ws308 Atech-WS308
  auriol_4ld6654 Auriol-4LD6654
  auriol_aft77b2 Auriol-AFT77B2
  auriol_afw2a1 Auriol-AFW2A1
  auriol_ahfl Auriol-AHFL
  auriol_hg02832 Auriol-HG02832
  auriol_hg04641a Auriol-HG04641A
  badger_orion_endpoint Orion-Endpoint
  badger_water Badger-ORION
  baldr_hcs528arf Baldr-HCS528ARF
  baldr_hcs706 Baldr-HCS706
  baldr_rain Baldr-Rain
  baldr_therm Baldr-E0666TH
  baylan_um1 Baylan-UM1
  blueline Blueline-PowerCost
  blyss Blyss-DC5ukwh
  bm5 BM5-v2
  bresser_3ch Bresser-3CH Bresser-3CHv0
  bresser_5in1 Bresser-5in1 Bresser-ProRainGauge
  bresser_6in1 Bresser-6in1
  bresser_7in1 Bresser-7in1 Bresser-CO2 Bresser-HCHOVOC
  bresser_leakage Bresser-Leakage
  bresser_lightning Bresser-Lightning
  bresser_st1005h Bresser-ST1005H
  bt_rain Biltema-Rain
  burnhardbbq BurnhardBBQ
  calibeur Calibeur-RF104
  came CAME-Atomo CAME-TWEE
  cardin Cardin-S466
  cavius Cavius-Door Cavius-Security
  celsia_czc1 Celsia-CZC1
  chamberlain_code Chamberlain-Code
  chuango Chuango-Security
  cmr113 Clipsal-CMR113
  companion_wtr001 Companion-WTR001
  cotech_36_7900 Cotech-367900
  cotech_36_7959 Cotech-367959
  cotech_36_9231 Cotech-369231
  cotech_ft0203 Cotech-FT0203
  ctt_life_power_hybrid CTT-Tag
  danfoss Danfoss-CFR
  davis_vantage Davis-VantagePro2
  davis_vp1 Davis-VantagePro1
  deltadore_x3d DeltaDore-X3D
  dickert_mahs Dickert-MAHS433
  directv DirecTV-RC66RX
  dish_remote_6_3 Dish-RC63
  ditec Ditec-GOL4
  dsc DSC-Security
  eberle_instat868r1 Eberle-Instat868r1
  ec3k Voltcraft-EC3k
  ecodhome EcoDHOME-SmartSocket EcoDHOME-Transmitter
  ecoeye EcoEye
  ecowitt Ecowitt-WH53
  ecowitt_lds01 Ecowitt-LDS01
  efergy_e2_classic Efergy-e2CT
  efth800 Eurochron-EFTH800
  elero Elero
  elro_db286a Elro-DB286A
  elsner_solexa Elsner-Solexa
  elster_power_meter Elster-PowerMeter Elster-PowerMeter2
  elv ELV-EM1000 ELV-WS2000
  emax Emax-EM3551H Lacrosse-WS6262
  emontx emonTx-Energy
  emos_e6016_rain EMOS-E6016R
  en2058 EN2058
  enocean_erp1 EnOcean-ERP1
  ert_idm IDM NETIDM
  ert_scm ERT-SCM
  esic_emt7110 ESIC-EMT7110
  esperanza_ews Esperanza-EWS
  esun_en2053 Esun-EN2053
  eurochron Eurochron-TH
  feron Feron-Remote
  fineoffset Alecto-WS1200v1 Alecto-WS1200v2 Fineoffset-WH0290 Fineoffset-WH0530 Fineoffset-WH51 Rosenborg-66796
  fineoffset_wh1080 Fineoffset-WHx080
  fineoffset_wh31l FineOffset-WH31L
  fineoffset_wh43 Fineoffset-WH43
  fineoffset_wh45 Fineoffset-WH45
  fineoffset_wh46 Fineoffset-WH46
  fineoffset_wh52 Fineoffset-WH52
  fineoffset_wh55 Fineoffset-WH55
  fineoffset_wn35 Fineoffset-WN35
  fineoffset_ws80 Fineoffset-WS80
  fineoffset_ws85 Fineoffset-WS85
  fineoffset_ws90 Fineoffset-WS90
  firstalert_onelink FirstAlert-OneLink
  flex User-defined
  florabest Florabest-FBTH1
  flowis Flowis
  forever_young_rth11 ForeverYoung-RTH11
  fsl_scoreboard FSL-Scoreboard
  ft004b FT-004B
  funkbus Funkbus-Remote
  gangqi GangQi-Remote
  gasmate_ba1008 Gasmate-BA1008
  ge_coloreffects GE-ColorEffects
  geevon Geevon-TX163
  geevon_tx19 Geevon-TX191
  generic_motion Generic-Motion
  generic_remote Generic-Remote
  generic_temperature_sensor Generic-Temperature
  geo_minim GEO-SoloIII GEO-minimCT GEO-minimDP
  govee Govee-Water
  govee_h5112 Govee-H5112
  govee_h5310 Govee-H5310
  gridstream LandisGyr-GS
  grill_thermometer RF-T0912
  gt_tmbbq05 GT-TMBBQ05
  gt_wt_02 GT-WT02
  gt_wt_03 GT-WT03
  hanwell_ml4000 Hanwell-ML4000
  hcs200 Jarolift-Remote Microchip-HCS200
  hcs361 Microchip-HCS361
  hcs362 Microchip-HCS362
  hideki Hideki-Rain Hideki-TS04 Hideki-Temperature Hideki-Wind
  hollarm Hollarm-Remote
  holman_ws5029 AOK-5056 Holman-WS5029
  hondaremote Honda-CarRemote
  honeywell Honeywell-Security
  honeywell_cm921 Honeywell-CM921
  honeywell_wdb Honeywell-ActivLink
  hormann Hormann-BiSecur
  ht680 HT680-Remote
  ibis_beacon IBIS-Beacon
  ido iDo-Remote
  infactory inFactory-TH
  inkbird_ith20r Inkbird-ITH20R
  inovalley-kw9015b Inovalley-kw9015b
  insteon Insteon
  intertechno Intertechno-Remote
  jasco Jasco-Security
  kedsum Kedsum-TH
  kerui Kerui-Security
  kidde_smoke Kidde-Smoke
  kinggates KingGates-Stylo4k
  klimalogg Klimalogg-Pro
  lacrosse LaCrosse-TX LaCrosse-TX5U
  lacrosse_breezepro LaCrosse-BreezePro
  lacrosse_tx141x LaCrosse-TX141B LaCrosse-TX141Bv2 LaCrosse-TX141Bv3 LaCrosse-TX141THBv2 LaCrosse-TX141W
  lacrosse_tx22uit LaCrosse-TX22UIT
  lacrosse_tx31u LaCrosse-TX31UIT
  lacrosse_tx34 LaCrosse-TX34IT
  lacrosse_wr1 LaCrosse-WR1
  lacrosse_ws6868 LaCrosse-TX231RW LaCrosse-TX232TH
  lacrosse_ws7000 LaCrosse-WS250019 LaCrosse-WS700015 LaCrosse-WS700016 LaCrosse-WS700020 LaCrosse-WS700022 LaCrosse-WS700027
  lightwave_rf Lightwave-RF
  lorawan LoRaWAN
  m_bus KNX-RF RADIAN Wireless-MBus
  malibu_surfband Malibu-SurfBand
  marantec Marantec-Remote
  marlec_solar Marlec-Solar
  martec_mplcd Martec-MPLCD
  maverick_et73 Maverick-ET73
  maverick_et73x Maverick-ET73x
  maverick_xr30 Maverick-XR30
  maverick_xr50 Maverick-XR50
  mcpower_kinetic McPower-Kinetic
  mebus Mebus-433
  megacode Megacode-Remote
  missil_ml0757 Missil-ML0757
  mueller_hotrod Mueller-HotRod
  netatmo_thw NetAtmo-TH NetAtmo-THW NetAtmo-Wind
  new_template New-Template
  newkaku KlikAanKlikUit-Switch
  nexa Nexa-Security
  nexus Nexus-Sauna Nexus-T Nexus-TH
  nice_flor_s Nice-FlorS
  norgo Norgo-NGE101
  oil_smart Oil-Ultrasonic
  oil_standard Oil-SonicStd
  oil_watchman Oil-SonicSmart
  omni Omni-Multisensor
  opel_mokka Opel-Mokka
  opus_xt300 Opus-XT300
  oregon_scientific Oregon-BHTR968 Oregon-BTHGN129 Oregon-BTHR918 Oregon-CM130 Oregon-CM160 Oregon-CM180 Oregon-CM180i Oregon-PCR800 Oregon-PCR800a Oregon-RGR968 Oregon-RTGN129 Oregon-RTGN318 Oregon-RTGR328N Oregon-THGR328N Oregon-THGR810 Oregon-THN132N Oregon-THN802 Oregon-UV800 Oregon-UVR128 Oregon-WGR800 Oregon-WGR968
  oregon_scientific_v1 Oregon-v1
  oregon_scientific_wmr500 Oregon-WMR500
  oria_wa150km Oria-WA150KM
  paradox_magellan Paradox-Magellan
  philips_aj3650 Philips-Temperature
  philips_aj7010 Philips-AJ7010
  phoenix Phoenix-V2
  power_smart PowerSmart-Remote
  proflame2 Proflame2-Remote
  prologue Prologue-TH
  proove Proove-Security
  quhwa Quhwa-Doorbell
  radiohead_ask RadioHead-ASK SensibleLiving-Moisture
  rainpoint RainPoint-Soil
  rainpoint_hcs012arf RainPoint-HCS012ARF
  regency_fan Regency-Remote
  revolt_nc5462 Revolt-NC5462
  revolt_zx7717 Revolt-ZX7717
  rftech RF-tech
  rfxmeter RfxMeter
  risco_agility Risco-RWX95P
  rubicson Rubicson-Temperature
  rubicson_48659 Rubicson-48659
  rubicson_pool_48942 Rubicson-48942
  s3318p Conrad-S3318P
  sainlogic_sa8 Sainlogic-SA8
  schou_72543_rain Schou-72543
  schraeder Schrader Schrader-EG53MA4 Schrader-MRXBC5A4
  scmplus SCMplus
  secplus_v1 Secplus-v1
  sharp_spc775 Sharp-SPC775
  silver_spring_mesh SilverSpring-Mesh
  silvercrest Silvercrest-Remote
  simplisafe SimpliSafe-Keypad SimpliSafe-Sensor
  simplisafe_gen3 SimpliSafe-Gen3
  smoke_gs558 Smoke-GS558
  solight_te44 Solight-TE44
  somfy_iohc Somfy-IOHC
  somfy_rts Somfy-RTS
  springfield Springfield-Soil
  srsmith_pool_srs_2c_tx SRSmith-SRS2CTX
  steelmate Steelmate
  telldus_ft0385r Telldus-FT0385R
  tfa_14_1504_v2 TFA-141504v2
  tfa_30_3196 TFA-303196
  tfa_30_3221 TFA-303221
  tfa_30_3307 TFA-303307
  tfa_30_390x TFA-303901 TFA-303902 TFA-303905
  tfa_drop_30.3233 TFA-Drop
  tfa_marbella TFA-Marbella
  tfa_pool_thermometer TFA-Pool
  tfa_twin_plus_30.3049 TFA-TwinPlus
  thermopro_tp11 Thermopro-TP11
  thermopro_tp12 Thermopro-TP12
  thermopro_tp28b ThermoPro-TP28b
  thermopro_tp82xb ThermoPro-TP828b ThermoPro-TP829b
  thermopro_tp86xb ThermoPro-TempSpikeXR
  thermopro_tx2 Thermopro-TX2
  thermopro_tx2c Thermopro-TX2C
  thermopro_tx7b ThermoPro-TX7B
  thermor Thermor-DG950
  thermor_a6n_132tx Thermor-A6N132TX
  tpms_airpuxem Airpuxem-TYH11EU6ZQ
  tpms_citroen Citroen
  tpms_eezrv EezTire-E618
  tpms_elantra2012 Elantra2012
  tpms_ford Ford
  tpms_gm GM-Aftermarket
  tpms_honda Honda-TRW
  tpms_hyundai_vdo Hyundai-VDO
  tpms_imars_t240 iMars-T240
  tpms_jansite Jansite
  tpms_jansite_solar Jansite-Solar
  tpms_jansite_ty468 Jansite-TY468
  tpms_jansite_ty588 Jansite-TY588
  tpms_jeep Jeep
  tpms_kia Kia
  tpms_mercedes_benz MercedesBenz-Sprinter
  tpms_nissan Nissan
  tpms_pmv107j PMV-107J
  tpms_porsche Porsche
  tpms_renault Renault
  tpms_renault_0435r Renault-0435R
  tpms_schrader_fsk Schrader-FSK
  tpms_schrader_motorcycle Schrader-Motorcycle
  tpms_sefis_m3 Sefis-M3
  tpms_smartire SmarTire-AM
  tpms_toyota Toyota
  tpms_truck Truck
  tpms_trw TRW
  tpms_valvecap_solar ValveCap-Solar
  ts_ft002 TS-FT002
  ttx201 Emos-TTX201
  twogig_key2e TwoGig-KEY2E345
  typhur_sync_gold ThermoMaven-WTP Typhur-SyncGold
  universalfanctrl UniFan-24V
  vaillant_vrt340f Vaillant-VRT340f
  vauno_en8822c Vauno-EN8822C
  vevor_7in1 Vevor-7in1
  vion_c6500 Vion-C6500
  vivint Vivint-Security
  watchman_plus Watchman-Plus
  watts_vision Watts-Vision
  watts_wfht_rf Watts-WFHTLCDRF
  waveman Waveman-Switch
  wec2103 WEC-2103
  wg_pb12v1 WG-PB12V1
  ws2032 WS2032
  wssensor Hyundai-WS
  wt0124 WT0124-Pool
  wt450 WT450-TH
  x10_rf X10-RF
  x10_sec X10-Security
  yale_hsa Yale-HSA
`

const byModel = new Map(files.trim().split('\n').flatMap((line) => {
  const [file, ...models] = line.trim().split(' ')
  return models.map((model) => [model, file] as const)
}))

/** The file that knows a model, without its ending. */
export const decoderFile = (model: string): string | undefined => byModel.get(model)
