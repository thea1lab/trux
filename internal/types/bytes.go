package types

import "github.com/claudioscheer/trux/internal/stdlib"

type BytesCallKind string

const (
	BytesCallFromString      BytesCallKind = BytesCallKind(stdlib.CallBytesFromString)
	BytesCallToString        BytesCallKind = BytesCallKind(stdlib.CallBytesToString)
	BytesCallAppendString    BytesCallKind = BytesCallKind(stdlib.CallBytesAppendString)
	BytesCallAppendBytes     BytesCallKind = BytesCallKind(stdlib.CallBytesAppendBytes)
	BytesCallEqual           BytesCallKind = BytesCallKind(stdlib.CallBytesEqual)
	BytesCallAppendUint32LE  BytesCallKind = BytesCallKind(stdlib.CallBytesAppendUint32LE)
	BytesCallAppendUint32BE  BytesCallKind = BytesCallKind(stdlib.CallBytesAppendUint32BE)
	BytesCallAppendInt32LE   BytesCallKind = BytesCallKind(stdlib.CallBytesAppendInt32LE)
	BytesCallAppendInt32BE   BytesCallKind = BytesCallKind(stdlib.CallBytesAppendInt32BE)
	BytesCallAppendInt64LE   BytesCallKind = BytesCallKind(stdlib.CallBytesAppendInt64LE)
	BytesCallAppendInt64BE   BytesCallKind = BytesCallKind(stdlib.CallBytesAppendInt64BE)
	BytesCallAppendFloat32LE BytesCallKind = BytesCallKind(stdlib.CallBytesAppendFloat32LE)
	BytesCallAppendFloat32BE BytesCallKind = BytesCallKind(stdlib.CallBytesAppendFloat32BE)
	BytesCallAppendFloat64LE BytesCallKind = BytesCallKind(stdlib.CallBytesAppendFloat64LE)
	BytesCallAppendFloat64BE BytesCallKind = BytesCallKind(stdlib.CallBytesAppendFloat64BE)
	BytesCallReadUint32LE    BytesCallKind = BytesCallKind(stdlib.CallBytesReadUint32LE)
	BytesCallReadUint32BE    BytesCallKind = BytesCallKind(stdlib.CallBytesReadUint32BE)
	BytesCallReadInt32LE     BytesCallKind = BytesCallKind(stdlib.CallBytesReadInt32LE)
	BytesCallReadInt32BE     BytesCallKind = BytesCallKind(stdlib.CallBytesReadInt32BE)
	BytesCallReadInt64LE     BytesCallKind = BytesCallKind(stdlib.CallBytesReadInt64LE)
	BytesCallReadInt64BE     BytesCallKind = BytesCallKind(stdlib.CallBytesReadInt64BE)
	BytesCallReadFloat32LE   BytesCallKind = BytesCallKind(stdlib.CallBytesReadFloat32LE)
	BytesCallReadFloat32BE   BytesCallKind = BytesCallKind(stdlib.CallBytesReadFloat32BE)
	BytesCallReadFloat64LE   BytesCallKind = BytesCallKind(stdlib.CallBytesReadFloat64LE)
	BytesCallReadFloat64BE   BytesCallKind = BytesCallKind(stdlib.CallBytesReadFloat64BE)
	BytesCallHexEncode       BytesCallKind = BytesCallKind(stdlib.CallBytesHexEncode)
	BytesCallHexDecode       BytesCallKind = BytesCallKind(stdlib.CallBytesHexDecode)
	BytesCallBase64Encode    BytesCallKind = BytesCallKind(stdlib.CallBytesBase64Encode)
	BytesCallBase64Decode    BytesCallKind = BytesCallKind(stdlib.CallBytesBase64Decode)
	BytesCallBase64URLEncode BytesCallKind = BytesCallKind(stdlib.CallBytesBase64URLEncode)
	BytesCallBase64URLDecode BytesCallKind = BytesCallKind(stdlib.CallBytesBase64URLDecode)
)

type BytesCallSig struct {
	Kind BytesCallKind
}
