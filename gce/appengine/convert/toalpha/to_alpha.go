// Copyright 2023 The LUCI Authors. All rights reserved.
// Use of this source code is governed under the Apache License, Version 2.0
// that can be found in the LICENSE file.

// toalpha contains functions that convert stable cloud protos to alpha cloud protos.
package toalpha

import (
	computealpha "google.golang.org/api/compute/v0.alpha"
	compute "google.golang.org/api/compute/v1"
)

func MapSlice[T any, U any](input []T, f func(T) U) []U {
	out := make([]U, len(input))
	for i, k := range input {
		out[i] = f(k)
	}
	return out
}

// Keep this functions in alphabetical order. They should be named after the type that they convert from stable to alpha. Thank you.

func AccessConfig(config *compute.AccessConfig) *computealpha.AccessConfig {
	return
}

func AttachedDiskInitializeParams(params *compute.AttachedDiskInitializeParams) *computealpha.AttachedDiskInitializeParams {
	if params == nil {
		return nil
	}
	return &computealpha.AttachedDiskInitializeParams{
		Architecture:                params.Architecture,
		Description:                 params.Description,
		DiskName:                    params.DiskName,
		DiskSizeGb:                  params.DiskSizeGb,
		DiskType:                    params.DiskType,
		Labels:                      params.Labels,
		Licenses:                    params.Licenses,
		OnUpdateAction:              params.OnUpdateAction,
		ProvisionedIops:             params.ProvisionedIops,
		ProvisionedThroughput:       params.ProvisionedThroughput,
		ReplicaZones:                params.ReplicaZones,
		ResourceManagerTags:         params.ResourceManagerTags,
		ResourcePolicies:            params.ResourcePolicies,
		SourceImage:                 params.SourceImage,
		SourceImageEncryptionKey:    CustomerEncryptionKey(params.SourceImageEncryptionKey),
		SourceSnapshot:              params.SourceSnapshot,
		SourceSnapshotEncryptionKey: CustomerEncryptionKey(params.SourceSnapshotEncryptionKey),
		ForceSendFields:             params.ForceSendFields,
		NullFields:                  params.NullFields,
	}
}

func AttachedDisk(disk *compute.AttachedDisk) *computealpha.AttachedDisk {
	if disk == nil {
		return nil
	}
	return &computealpha.AttachedDisk{
		Architecture:                 disk.Architecture,
		AutoDelete:                   disk.AutoDelete,
		Boot:                         disk.Boot,
		DeviceName:                   disk.DeviceName,
		DiskEncryptionKey:            CustomerEncryptionKey(disk.DiskEncryptionKey),
		DiskSizeGb:                   disk.DiskSizeGb,
		ForceAttach:                  disk.ForceAttach,
		GuestOsFeatures:              MapSlice(disk.GuestOsFeatures, GuestOsFeature),
		Index:                        disk.Index,
		InitializeParams:             AttachedDiskInitializeParams(disk.InitializeParams),
		Interface:                    disk.Interface,
		Kind:                         disk.Kind,
		Licenses:                     disk.Licenses,
		Mode:                         disk.Mode,
		SavedState:                   disk.SavedState,
		ShieldedInstanceInitialState: InitialStateConfig(disk.ShieldedInstanceInitialState),
		Source:                       disk.Source,
		Type:                         disk.Type,
		ForceSendFields:              disk.ForceSendFields,
		NullFields:                   disk.NullFields,
	}
}

func CustomerEncryptionKey(key *compute.CustomerEncryptionKey) *computealpha.CustomerEncryptionKey {
	if key == nil {
		return nil
	}
	return &computealpha.CustomerEncryptionKey{
		KmsKeyName:           key.KmsKeyName,
		KmsKeyServiceAccount: key.KmsKeyServiceAccount,
		RawKey:               key.RawKey,
		RsaEncryptedKey:      key.RsaEncryptedKey,
		Sha256:               key.Sha256,
		ForceSendFields:      key.ForceSendFields,
		NullFields:           key.NullFields,
	}
}

func FileContentBuffer(buffer *compute.FileContentBuffer) *computealpha.FileContentBuffer {
	if buffer == nil {
		return nil
	}
	return &computealpha.FileContentBuffer{
		Content:         buffer.Content,
		FileType:        buffer.FileType,
		ForceSendFields: buffer.ForceSendFields,
		NullFields:      buffer.NullFields,
	}
}

func GuestOsFeature(feature *compute.GuestOsFeature) *computealpha.GuestOsFeature {
	if feature == nil {
		return nil
	}
	return &computealpha.GuestOsFeature{
		Type:            feature.Type,
		ForceSendFields: feature.ForceSendFields,
		NullFields:      feature.NullFields,
	}
}

func InitialStateConfig(config *compute.InitialStateConfig) *computealpha.InitialStateConfig {
	if config == nil {
		return nil
	}
	return &computealpha.InitialStateConfig{
		Dbs:             MapSlice(config.Dbs, FileContentBuffer),
		Dbxs:            MapSlice(config.Dbxs, FileContentBuffer),
		Keks:            MapSlice(config.Keks, FileContentBuffer),
		Pk:              FileContentBuffer(config.Pk),
		ForceSendFields: config.ForceSendFields,
		NullFields:      config.NullFields,
	}
}

func NetworkInterface(intf *compute.NetworkInterface) *computealpha.NetworkInterface {
	if intf == nil {
		return nil
	}
	return &computealpha.NetworkInterface{
		AccessConfigs:            intf.AccessConfigs,
		AliasIpRanges:            intf.AliasIpRanges,
		Fingerprint:              intf.Fingerprint,
		InternalIpv6PrefixLength: intf.InternalIpv6PrefixLength,
		Ipv6AccessConfigs:        intf.Ipv6AccessConfigs,
		Ipv6AccessType:           intf.Ipv6AccessType,
		Ipv6Address:              intf.Ipv6Address,
		Kind:                     intf.Kind,
		Name:                     intf.Name,
		Network:                  intf.Network,
		NetworkAttachment:        intf.NetworkAttachment,
		NetworkIP:                intf.NetworkIP,
		NicType:                  intf.NicType,
		QueueCount:               intf.QueueCount,
		StackType:                intf.StackType,
		Subnetwork:               intf.Subnetwork,
		ForceSendFields:          intf.ForceSendFields,
		NullFields:               intf.NullFields,
	}
}
