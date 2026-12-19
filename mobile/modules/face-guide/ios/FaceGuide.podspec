Pod::Spec.new do |s|
  s.name = 'FaceGuide'
  s.version = '1.0.0'
  s.summary = 'Live employee face guidance'
  s.homepage = 'https://github.com/samedozturk/BarbershopCustomerManagement'
  s.author = 'Barbershop'
  s.license = 'Private'
  s.source = { :git => s.homepage }
  s.platforms = { :ios => '16.4' }
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.source_files = '*.swift'
  s.frameworks = 'AVFoundation', 'Vision'
end
