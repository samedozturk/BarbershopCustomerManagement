module.exports = ({ config }) => {
  if (process.env.BARBER_ANDROID_LAN_TEST !== '1') return config;
  return {
    ...config,
    name: 'Berber Yönetimi Test',
    android: { ...config.android, package: 'com.barbershop.management.test' },
    plugins: [...(config.plugins ?? []), './plugins/withAndroidLan'],
  };
};
