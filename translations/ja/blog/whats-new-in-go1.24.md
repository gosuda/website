---
id: 149c0672eec2caba57477612564e9368
author: Lemon Mint
title: 'Go 1.24リリース概要: Swiss Table Maps、ML-KEM、os.Root、およびtesting/synctest'
description: 'Go 1.24の技術概要: Swiss Table built-in maps、crypto/mlkem (FIPS 203)、TLS Encrypted Client Hello、runtime.AddCleanup、os.Root、およびtesting/synctest。'
language: ja
date: 2024-12-20T00:23:21.60729Z
path: /blog/posts/whats-new-in-go-1-24-z83ff24d2
category: release
---

Go 1.24は、パフォーマンス、セキュリティ、および開発者体験に焦点を当てた一連の機能強化を導入する重要なリリースとなりつつある。これらの変更は、現代的なアプリケーションを構築する上でGoをさらに強力かつ効率的にすることを目的としている。

## パフォーマンスの向上

一連の代表的なベンチマークにおいて、CPU overheadを2〜3%削減する全般的なパフォーマンス向上が実現されている。これらの改善には、新しいbuilt-in map実装、小規模オブジェクトのより効率的なmemory allocation、および新しいruntime内部mutex実装が含まれる。結果はアプリケーションによって異なる場合がある。

## Post-Quantum暗号

ML-KEM-768およびML-KEM-1024を実装する`crypto/mlkem`パッケージが導入された。ML-KEMは、以前はKyberとして知られ、FIPS 203で規定されているpost-quantum key exchangeメカニズムである。この追加により、Goは暗号セキュリティの将来に備えることが可能となる。

## TLSの強化

TLSにおけるEncrypted Client Hello (ECH)のサポートが追加された。この機能は`Config.EncryptedClientHelloKeys`フィールドを設定することで有効化でき、TLS接続のプライバシーとセキュリティを向上させる。

## 新しいSwiss Table Map

より優れたパフォーマンスを実現するための強化されたmap実装である。この新しい実装はSwiss Tablesに基づいており、`GOEXPERIMENT=noswissmap`ビルドフラグで無効化することができる。

## Sync Mapの更新

`sync.Map`におけるmap変更のパフォーマンスが向上した。大規模なmapにおいて、互いに素なキー集合に対する変更が競合する可能性が大幅に低下しており、mapからの低競合な読み込みを達成するための立ち上がり時間も不要となった。問題が発生した場合は、`GOEXPERIMENT=nosynchashtriemap`を使用して以前の実装に戻すことができる。

## JSON Marshalingの強化

JSON marshaling時により賢明な構造体フィールドの省略を行うための、新しい`omitempty`タグオプションである。marshalingの際、`omitempty`オプションが指定された構造体フィールドは、その値がゼロである場合に省略される。フィールドの型が`IsZero() bool`メソッドを持つ場合、値がゼロであるかどうかの判定にはそのメソッドが使用される。

## Runtime Cleanup

より優れたリソース管理のために、`SetFinalizer`を置き換える`AddCleanup`関数が導入された。`SetFinalizer`とは異なり、finalizationのために紐付けられたオブジェクトを復活させることはなく、単一のオブジェクトに複数のcleanupを紐付けることが可能である。新規のコードでは、`SetFinalizer`よりも`AddCleanup`の使用が推奨される。

## go.modにおけるTool Directives

`go.mod`内のtool directivesを用いた、実行可能ファイルの依存関係追跡が改善された。これにより、慣例的に「tools.go」と命名されたファイルにツールをblank importとして追加するという従来の回避策が不要となる。

## ディレクトリ制限付きアクセス

制御されたfilesystem操作のための新しい`os.Root`型が導入された。`os.Root`型は特定のディレクトリ内でfilesystem操作を実行する機能を提供し、指定されたパス外へのアクセスを防止する。

## テストの改善

並行コードのテストのための新しい`testing/synctest`パッケージが導入された。`synctest.Run`関数は隔離された「bubble」内でgoroutineのグループを起動し、`synctest.Wait`関数は現在のbubble内のすべてのgoroutineがブロックするまで待機する。このパッケージは実験的であり、ビルド時に`GOEXPERIMENT=synctest`を設定して有効化する必要がある。

## Build Cache

より高速な実行のために、`go run`の実行可能ファイルがキャッシュされるようになった。これにより、キャッシュサイズが増大する代わりに、繰り返しの実行が高速化される。

## Cgoパフォーマンス

より優れたCgoパフォーマンスを実現するための新しい`#cgo noescape`および`#cgo nocallback`アノテーションが導入された。`#cgo noescape cFunctionName`は、C関数に渡されたメモリがエスケープしないことをコンパイラに通知する。`#cgo nocallback cFunctionName`は、そのC関数がいかなるGo関数もコールバックしないことをコンパイラに通知する。

## Weak Pointers

メモリ回収を妨げることなく安全にメモリを参照するためのweak pointersがサポートされた。weak pointersは、値の関連付けのためのweak maps、canonicalizations maps、および各種キャッシュといった、メモリ効率の高いデータ構造の作成を可能にするために提供される低水準プリミティブである。

## ベンチマークの改善

より高速でエラーの発生しにくいベンチマークを実現するための新しい`testing.B.Loop`メソッドが導入された。ベンチマーク関数は`-count`ごとに正確に1回実行されるため、高コストなセットアップおよびクリーンアップ手順は1回のみ実行される。関数呼び出しの引数と戻り値は保持され、コンパイラがループ本体を完全に最適化して削除することを防ぐ。

Go 1.24は、言語およびそのエコシステムのさまざまな側面において大幅な改善を提供する重要なリリースとなりつつある。

![Go 1.24の概要](/assets/images/whats-new-in-go1.24/overview.webp)
