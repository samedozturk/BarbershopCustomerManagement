module.exports = ({ config }) => {
  if (process.env.BARBER_ANDROID_LAN_TEST !== '1') return config;
  const versionCode = process.env.BARBER_ANDROID_VERSION_CODE;
  if (versionCode != null && (!/^\d+$/.test(versionCode) || Number(versionCode) < 2 || Number(versionCode) > 2100000000)) {
    throw new Error('Geçersiz Android sürüm kodu.');
  }
  return {
    ...config,
    name: 'Berber Yönetimi Test',
    android: {
      ...config.android,
      ...(process.env.BARBER_GOOGLE_SERVICES_FILE && { googleServicesFile: process.env.BARBER_GOOGLE_SERVICES_FILE }),
      package: 'com.barbershop.management.test',
      ...(versionCode && { versionCode: Number(versionCode) }),
    },
    plugins: [...(config.plugins ?? []), './plugins/withAndroidLan'],
  };
};
