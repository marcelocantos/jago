require "yaml"
require "set"

# Read model files independently of the translator's own coverage checker.
model = Set.new
Dir["packs/models/jdk-*.yaml"].sort.each do |path|
  YAML.load_file(path, aliases: true).fetch("types").each do |owner, spec|
    (spec&.fetch("members", nil) || {}).each_key { |key| model.add("#{owner}.#{key}") }
  end
end
rows = File.readlines("packs/models/jdk-coverage.tsv", chomp: true).reject { |l| l.start_with?("#") }.map { |l| l.split("\t") }
inventory = rows.map(&:first).to_set
puts "model #{model.size}, table #{inventory.size}, rows #{rows.size}"
puts "missing: #{(model - inventory).sort.inspect}"
puts "extra: #{(inventory - model).sort.inspect}"
rows.group_by { |r| r[1] }.each { |k, a| puts "#{k} #{a.size}" }
rows.reject { |r| %w[gen case case-noargs case25].include?(r[1]) }.each { |r| puts r.join("\t") }
