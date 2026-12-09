#!/usr/bin/env ruby
# Adds the PacketTunnel extension and the shared Swift files to a Flutter
# Runner project (iOS or macOS). Safe to run again. Needs the xcodeproj gem
# (it comes with CocoaPods on macOS):
#   ruby packaging/apple/add_tunnel.rb apps/spvpn ios
#   ruby packaging/apple/add_tunnel.rb apps/spvpn macos
require 'xcodeproj'

app_dir, os = ARGV
abort 'usage: add_tunnel.rb APP_DIR ios|macos' unless app_dir && %w[ios macos].include?(os)
ios = os == 'ios'
osname = ios ? 'iOS' : 'macOS'
platform = ios ? :ios : :osx
deploy = ios ? '15.0' : '12.0'
group_id = ios ? 'group.com.snatchpark.spvpn' : '$(TeamIdentifierPrefix)com.snatchpark.spvpn'
project = Xcodeproj::Project.open(File.join(app_dir, os, 'Runner.xcodeproj'))
runner = project.targets.find { |t| t.name == 'Runner' } or abort 'no Runner target'

# Files in ../apple, shared by the iOS and macOS projects.
group = project.main_group['SnatchPark'] || project.main_group.new_group('SnatchPark')
ref = lambda do |path|
  full = "../apple/#{path}"
  group.files.find { |f| f.path == full } || group.new_reference(full, :project)
end
store = ref.call('Shared/SharedStore.swift')
provider = ref.call('PacketTunnel/PacketTunnelProvider.swift')
channel = ref.call('Runner/TunnelChannel.swift')
core = ref.call('Frameworks/Spvpncore.xcframework')
core.last_known_file_type = 'wrapper.xcframework'
ref.call("PacketTunnel/Info-#{osname}.plist")
ref.call("PacketTunnel/PacketTunnel-#{osname}.entitlements")

add_source = lambda do |target, file|
  target.source_build_phase.add_file_reference(file, true)
end
add_ne = lambda do |target|
  have = target.frameworks_build_phase.files_references.any? { |r| r && r.path.to_s.end_with?('NetworkExtension.framework') }
  target.add_system_framework('NetworkExtension') unless have
end
add_framework = lambda do |target, file|
  phase = target.frameworks_build_phase
  phase.add_file_reference(file, true) unless phase.files_references.include?(file)
end

ext = project.targets.find { |t| t.name == 'PacketTunnel' } ||
      project.new_target(:app_extension, 'PacketTunnel', platform, deploy)
list = ext.build_configuration_list
if list['Profile'].nil?
  prof = project.new(Xcodeproj::Project::Object::XCBuildConfiguration)
  prof.name = 'Profile'
  prof.build_settings = list['Release'].build_settings.dup
  list.build_configurations << prof
end

common = lambda do |s|
  s['FRAMEWORK_SEARCH_PATHS'] = ['$(inherited)', '$(PROJECT_DIR)/../apple/Frameworks']
  s['OTHER_LDFLAGS'] = ['$(inherited)', '-lresolv']
  s['SPVPN_APP_GROUP'] = group_id
end

ext.build_configurations.each do |c|
  # Same Flutter xcconfig as the Runner: FLUTTER_BUILD_NAME and NUMBER.
  rc = runner.build_configuration_list[c.name]
  c.base_configuration_reference = rc.base_configuration_reference if rc
  s = c.build_settings
  common.call(s)
  s['PRODUCT_NAME'] = '$(TARGET_NAME)'
  s['PRODUCT_BUNDLE_IDENTIFIER'] = 'com.snatchpark.spvpn.PacketTunnel'
  s['INFOPLIST_FILE'] = "../apple/PacketTunnel/Info-#{osname}.plist"
  s['GENERATE_INFOPLIST_FILE'] = 'NO'
  s['CODE_SIGN_ENTITLEMENTS'] = "../apple/PacketTunnel/PacketTunnel-#{osname}.entitlements"
  s['MARKETING_VERSION'] = '$(FLUTTER_BUILD_NAME)'
  s['CURRENT_PROJECT_VERSION'] = '$(FLUTTER_BUILD_NUMBER)'
  s['SWIFT_VERSION'] = '5.0'
  s['SKIP_INSTALL'] = 'YES'
  s['ENABLE_BITCODE'] = 'NO'
  if ios
    s['IPHONEOS_DEPLOYMENT_TARGET'] = deploy
    s['TARGETED_DEVICE_FAMILY'] = '1,2'
    s['LD_RUNPATH_SEARCH_PATHS'] = ['$(inherited)', '@executable_path/Frameworks', '@executable_path/../../Frameworks']
  else
    s['MACOSX_DEPLOYMENT_TARGET'] = deploy
    s['LD_RUNPATH_SEARCH_PATHS'] = ['$(inherited)', '@executable_path/../Frameworks', '@executable_path/../../../../Frameworks']
  end
end
[store, provider].each { |f| add_source.call(ext, f) }
add_ne.call(ext)
add_framework.call(ext, core)

# Runner: the channel, the core, NetworkExtension, the extension inside.
[store, channel].each { |f| add_source.call(runner, f) }
add_ne.call(runner)
add_framework.call(runner, core)
runner.build_configurations.each do |c|
  s = c.build_settings
  common.call(s)
  if ios
    s['CODE_SIGN_ENTITLEMENTS'] = '../apple/Runner/Runner-iOS.entitlements'
    s['IPHONEOS_DEPLOYMENT_TARGET'] = deploy
  else
    s['MACOSX_DEPLOYMENT_TARGET'] = deploy
  end
end
runner.add_dependency(ext) unless runner.dependencies.any? { |d| d.target == ext }
embed = runner.copy_files_build_phases.find { |p| p.name == 'Embed Foundation Extensions' }
unless embed
  embed = runner.new_copy_files_build_phase('Embed Foundation Extensions')
  embed.symbol_dst_subfolder_spec = :plug_ins
end
unless embed.files_references.include?(ext.product_reference)
  bf = embed.add_file_reference(ext.product_reference, true)
  bf.settings = { 'ATTRIBUTES' => ['RemoveHeadersOnCopy'] }
end
# Embed before the Flutter script phases (avoids a build cycle in Xcode).
runner.build_phases.delete(embed)
idx = runner.build_phases.index(runner.frameworks_build_phase) || 0
runner.build_phases.insert(idx + 1, embed)

project.save
puts "#{os}: PacketTunnel target ready"
