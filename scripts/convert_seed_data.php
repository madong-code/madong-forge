<?php

/**
 * 一次性转换脚本：原版 resource/data/*.php PHP 数组 → Go seeder 用的 JSON。
 *
 * 用法：php scripts/convert_seed_data.php
 * 输出：database/seeders/data/{config/config.json,dict/dict.json,menu/admin.json,menu/web.json}
 * 转换后以节点数校验与原版一致（见 scripts 输出统计）。
 */

declare(strict_types=1);

$map = [
    'config/config.json' => 'D:/Work/go/.ref/madong-admin/resource/data/config/config.php',
    'dict/dict.json'     => 'D:/Work/go/.ref/madong-admin/resource/data/dict/dict.php',
    'menu/admin.json'    => 'D:/Work/go/.ref/madong-admin/resource/data/menu/admin.php',
    'menu/web.json'      => 'D:/Work/go/.ref/madong-admin/resource/data/menu/web.php',
];

$base = __DIR__ . '/../database/seeders/data/';

/**
 * 统计树形节点总数（含根），供转换结果核对。
 */
function countNodes(array $items): int
{
    $count = 0;
    $walk = function ($node) use (&$walk, &$count) {
        if (!is_array($node)) {
            return;
        }
        $count++;
        if (!empty($node['children']) && is_array($node['children'])) {
            foreach ($node['children'] as $child) {
                $walk($child);
            }
        }
    };
    foreach ($items as $item) {
        $walk($item);
    }

    return $count;
}

foreach ($map as $out => $in) {
    if (!is_file($in)) {
        fwrite(STDERR, "missing source: $in\n");
        exit(1);
    }
    $data = include $in;
    if (!is_array($data)) {
        fwrite(STDERR, "source did not return an array: $in\n");
        exit(1);
    }
    $json = json_encode($data, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_PRETTY_PRINT);
    if ($json === false) {
        fwrite(STDERR, "encode failed for $out: " . json_last_error_msg() . "\n");
        exit(1);
    }
    $target = $base . $out;
    $dir = dirname($target);
    if (!is_dir($dir)) {
        mkdir($dir, 0777, true);
    }
    file_put_contents($target, $json . "\n");

    $stats = is_array($data) ? countNodes($data) : 0;
    printf("%-22s nodes=%-6d bytes=%d -> %s\n", $out, $stats, strlen($json), $target);
}

echo "conversion done.\n";
